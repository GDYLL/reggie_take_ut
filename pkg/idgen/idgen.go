// Package idgen 生成雪花 ID。表主键是不自增的 bigint，须由应用生成，
// 作用等同 Java 版 MyBatis-Plus 的 ASSIGN_ID。
package idgen

import (
	"sync"
	"time"
)

const (
	epoch   = 1288834974657 // 与 MyBatis-Plus 一致，新 ID 才会大于种子数据里的旧 ID
	node    = 1
	seqBits = 12
	seqMask = 1<<seqBits - 1
)

var (
	mu   sync.Mutex
	last int64
	seq  int64
)

// Next 返回单进程内唯一且递增的 ID
func Next() int64 {
	mu.Lock()
	defer mu.Unlock()

	now := time.Now().UnixMilli()
	if now < last { // 时钟回拨时沿用上次的时间，保证不重复
		now = last
	}
	if now == last {
		seq = (seq + 1) & seqMask
		if seq == 0 {
			now++
		}
	} else {
		seq = 0
	}
	last = now
	return (now-epoch)<<22 | node<<seqBits | seq
}
