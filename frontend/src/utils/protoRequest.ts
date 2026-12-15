// 按 proto 消息收发的请求：请求体用生成类型的 toJSON 编码，返回值用 fromJSON 解码（int64 成数字、时间成 Date），
// 调用方拿到的是消息本身，不经手 HTTP 响应和 JSON。
import type { AxiosRequestConfig } from 'axios'
import request from '@/utils/request'

/** 生成类型的编解码（ts-proto 的 fromJSON / toJSON） */
export interface Codec<T> {
  fromJSON(object: unknown): T
  toJSON(message: T): unknown
}

export const getAs = async <T>(codec: Codec<T>, url: string, config?: AxiosRequestConfig): Promise<T> =>
  codec.fromJSON((await request.get<unknown>(url, config)).data)

export const postAs = async <T>(codec: Codec<T>, url: string, body: unknown, config?: AxiosRequestConfig): Promise<T> =>
  codec.fromJSON((await request.post<unknown>(url, body, config)).data)

export const putAs = async <T>(codec: Codec<T>, url: string, body: unknown, config?: AxiosRequestConfig): Promise<T> =>
  codec.fromJSON((await request.put<unknown>(url, body, config)).data)

/** 不要回应内容的 POST */
export const postOnly = async (url: string, body: unknown, config?: AxiosRequestConfig): Promise<void> => {
  await request.post(url, body, config)
}

/** 不要回应内容的 DELETE */
export const deleteOnly = async (url: string, config?: AxiosRequestConfig): Promise<void> => {
  await request.delete(url, config)
}
