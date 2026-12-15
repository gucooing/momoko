// Package ndjson 按行读一行一条 JSON 的流（Agent 进程的标准输出）：一行多长都读完，不会因为一行太长停下来；
// 超过上限的一行不留内容，只留开头几百字节（够认出它是什么），免得撑爆内存。
package ndjson

import (
	"bufio"
	"errors"
	"io"
)

// MaxLine 一行最长多少字节：一条消息可能带着几张图片（每张几 MB）。
const MaxLine = 256 << 20

// HeadSize 超长的一行留下开头这么多字节。
const HeadSize = 256

// Reader 一行一行读。
type Reader struct {
	r *bufio.Reader
}

func NewReader(r io.Reader) *Reader {
	return &Reader{r: bufio.NewReaderSize(r, 64<<10)}
}

// Next 读下一行，不含换行符；超过 MaxLine 的行读完但只留开头 HeadSize 字节，over 为 true。
// 读到流的末尾时 err 为 io.EOF（最后不带换行的那行照样给）。
func (r *Reader) Next() (line []byte, over bool, err error) {
	for {
		chunk, err := r.r.ReadSlice('\n')
		if !over {
			line = append(line, chunk...)
			if len(line) > MaxLine {
				over, line = true, append([]byte(nil), line[:HeadSize]...)
			}
		}
		if errors.Is(err, bufio.ErrBufferFull) {
			continue
		}
		if !over && len(line) > 0 && line[len(line)-1] == '\n' {
			line = line[:len(line)-1]
		}
		return line, over, err
	}
}
