package protocol

import (
	"io"
	"net"
	"sync"
	"sync/atomic"
)

// FlowStats 记录一条双向数据流的字节计数。
//
//	AB = 从 a 读到并写入 b 的字节数（a->b 方向）
//	BA = 从 b 读到并写入 a 的字节数（b->a 方向）
type FlowStats struct {
	AB atomic.Int64
	BA atomic.Int64
}

// PipeCounted 在 a 与 b 之间双向转发数据并统计各方向字节数。
// 注意：计数包装会禁用 Linux 的 splice 零拷贝快路径，改为带缓冲的用户态拷贝；
// 对于 SSH / RDP / HTTP 等内网穿透场景，128KB 缓冲已足够。
func PipeCounted(a, b net.Conn, st *FlowStats) { pipe(a, b, st) }

// pipe 是双向转发的统一实现。st 为 nil 时保持原生 io.CopyBuffer 路径（splice 快路径）。
func pipe(a, b net.Conn, st *FlowStats) {
	var once sync.Once
	closeBoth := func() {
		once.Do(func() {
			a.Close()
			b.Close()
		})
	}
	var wg sync.WaitGroup
	wg.Add(2)
	if st == nil {
		go func() {
			defer wg.Done()
			defer closeBoth()
			io.CopyBuffer(a, b, make([]byte, copyBufferSize))
		}()
		go func() {
			defer wg.Done()
			defer closeBoth()
			io.CopyBuffer(b, a, make([]byte, copyBufferSize))
		}()
	} else {
		go func() {
			defer wg.Done()
			defer closeBoth()
			io.CopyBuffer(&countingWriter{w: a, n: &st.BA}, b, make([]byte, copyBufferSize))
		}()
		go func() {
			defer wg.Done()
			defer closeBoth()
			io.CopyBuffer(&countingWriter{w: b, n: &st.AB}, a, make([]byte, copyBufferSize))
		}()
	}
	wg.Wait()
}

// countingWriter 包装一个 io.Writer，每完成一次写入后累加字节计数。
type countingWriter struct {
	w io.Writer
	n *atomic.Int64
}

func (c *countingWriter) Write(p []byte) (int, error) {
	n, err := c.w.Write(p)
	c.n.Add(int64(n))
	return n, err
}
