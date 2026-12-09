package response

import (
	"context"
	stdjson "encoding/json"
	"errors"
	stdhttp "net/http"

	kerrors "github.com/go-kratos/kratos/v2/errors"
	"github.com/go-kratos/kratos/v2/log"
	"github.com/go-kratos/kratos/v2/middleware"
	"google.golang.org/genproto/googleapis/api/httpbody"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
)

const (
	defaultSuccessCode    = stdhttp.StatusOK
	defaultSuccessMessage = "success"
	contentTypeJSON       = "application/json"
)

var protoJSONMarshalOptions = protojson.MarshalOptions{
	EmitUnpopulated: true,
}

// Envelope is the unified HTTP response body.
type Envelope struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    any    `json:"data"`
}

// Middleware wraps successful replies with a unified response envelope.
func Middleware() middleware.Middleware {
	return func(handler middleware.Handler) middleware.Handler {
		return func(ctx context.Context, req any) (any, error) {
			reply, err := handler(ctx, req)
			if err != nil {
				return nil, err
			}
			if reply, ok := unwrapEnvelope(reply); ok {
				return reply, nil
			}
			return Envelope{
				Code:    defaultSuccessCode,
				Message: defaultSuccessMessage,
				Data:    normalizeData(reply),
			}, nil
		}
	}
}

// Error 接口错误。状态码只有两种：业务错误一律 400，凭证失效（token 无效或过期、签名不对）为 401；
// 404、405 等留给框架（路由不存在等），不和业务错误混用。
type Error struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	// internal 内部错误（数据库、文件、网络等）：Message 带原始错误，只给登录后的后台管理员看
	internal bool
}

func (e Error) Error() string {
	return e.Message
}

// BadRequest 业务错误（HTTP 400）。
func BadRequest(message string) error {
	return Error{Code: stdhttp.StatusBadRequest, Message: message}
}

// Unauthorized 凭证失效（HTTP 401）：前端据此刷新登录或重新登录。
func Unauthorized(message string) error {
	return Error{Code: stdhttp.StatusUnauthorized, Message: message}
}

// Internal 内部错误（HTTP 400，和以前的系统错误一样）：消息里带原始错误，方便后台管理员排查；
// 不用登录就能调的接口经 HideInternal 换成通用提示，不把原始错误给匿名的人看。
func Internal(message string) error {
	return Error{Code: stdhttp.StatusBadRequest, Message: message, internal: true}
}

// HideInternal 把内部错误换成 public，原始错误记日志；没包装过、直接冒上来的错误（数据库、网络等）也一样处理。
// 业务错误和 Kratos 错误（参数校验、找不到路由等）原样返回。
func HideInternal(err error, public string) error {
	if err == nil {
		return nil
	}
	var e Error
	if errors.As(err, &e) {
		if !e.internal {
			return err
		}
		log.Errorf("内部错误（没有返回给调用方）：%s", e.Message)
		return Error{Code: e.Code, Message: public}
	}
	var ke *kerrors.Error
	if errors.As(err, &ke) {
		return err
	}
	log.Errorf("内部错误（没有返回给调用方）：%v", err)
	return Error{Code: stdhttp.StatusInternalServerError, Message: public}
}

// HideInternalMiddleware 对经过它的全部请求做 HideInternal（面向匿名用户的服务用）。
func HideInternalMiddleware(public string) middleware.Middleware {
	return func(handler middleware.Handler) middleware.Handler {
		return func(ctx context.Context, req any) (any, error) {
			reply, err := handler(ctx, req)
			return reply, HideInternal(err, public)
		}
	}
}

// ResponseEncoder encodes successful responses as unified JSON. 回 google.api.HttpBody 的接口（下载文件）原样写出内容与类型，不包 JSON。
func ResponseEncoder(w stdhttp.ResponseWriter, r *stdhttp.Request, v any) error {
	if body, ok := v.(*httpbody.HttpBody); ok {
		w.Header().Set("Content-Type", body.GetContentType())
		_, err := w.Write(body.GetData())
		return err
	}
	envelope, ok := unwrapEnvelope(v)
	if !ok {
		envelope = Envelope{
			Code:    defaultSuccessCode,
			Message: defaultSuccessMessage,
			Data:    normalizeData(v),
		}
	}
	body, err := marshalEnvelope(envelope)
	if err != nil {
		return err
	}
	w.Header().Set("Content-Type", contentTypeJSON)
	_, err = w.Write(body)
	return err
}

// ErrorEncoder encodes errors as unified JSON. 业务代码返回的普通 error 按业务错误（400）处理；
// 框架自己的错误（路由不存在 404、参数校验 400、panic 恢复 500 等）保留原状态码。
func ErrorEncoder(w stdhttp.ResponseWriter, r *stdhttp.Request, err error) {
	reply, ok := unwrapEnvelope(err)
	if !ok {
		var ke *kerrors.Error
		if !errors.As(err, &ke) {
			reply, ok = unwrapEnvelope(BadRequest(err.Error()))
		}
	}
	if !ok {
		se := kerrors.FromError(err)
		message := se.Message
		if message == "" {
			message = stdhttp.StatusText(int(se.Code))
			if message == "" {
				message = "error"
			}
		}
		reply = Envelope{
			Code:    int(se.Code),
			Message: message,
			Data:    emptyData(),
		}
	}

	body, marshalErr := marshalEnvelope(reply)
	if marshalErr != nil {
		w.WriteHeader(stdhttp.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", contentTypeJSON)
	w.WriteHeader(reply.Code)
	_, _ = w.Write(body)
}

// WriteError writes a unified error response and is useful in HTTP filters.
func WriteError(w stdhttp.ResponseWriter, r *stdhttp.Request, err error) {
	ErrorEncoder(w, r, err)
}

func Write(w stdhttp.ResponseWriter, r *stdhttp.Request, body []byte) {
	w.WriteHeader(stdhttp.StatusOK)
	_, _ = w.Write(body)
}

func unwrapEnvelope(v any) (Envelope, bool) {
	switch env := v.(type) {
	case Error:
		return Envelope{
			Code:    env.Code,
			Message: env.Message,
			Data:    nil,
		}, true
	case Envelope:
		return env, true
	case *Envelope:
		if env == nil {
			return Envelope{}, false
		}
		return *env, true
	default:
		return Envelope{}, false
	}
}

func marshalEnvelope(envelope Envelope) ([]byte, error) {
	rawData, err := marshalData(normalizeData(envelope.Data))
	if err != nil {
		return nil, err
	}
	payload := struct {
		Code    int                `json:"code"`
		Message string             `json:"message"`
		Data    stdjson.RawMessage `json:"data"`
	}{
		Code:    envelope.Code,
		Message: envelope.Message,
		Data:    stdjson.RawMessage(rawData),
	}
	return stdjson.Marshal(payload)
}

func normalizeData(data any) any {
	if data == nil {
		return emptyData()
	}
	return data
}

func marshalData(data any) ([]byte, error) {
	switch value := data.(type) {
	case stdjson.Marshaler:
		return value.MarshalJSON()
	case proto.Message:
		return protoJSONMarshalOptions.Marshal(value)
	default:
		return stdjson.Marshal(value)
	}
}

func emptyData() map[string]any {
	return map[string]any{}
}
