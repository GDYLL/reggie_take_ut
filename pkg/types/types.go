// Package types 定义前端 JSON 与数据库之间需要特殊转换的字段类型。
package types

import (
	"bytes"
	"database/sql/driver"
	"fmt"
	"math/big"
	"strconv"
	"strings"
	"time"
)

// unquote 去掉 JSON 字符串的引号；null 和空串都返回 ""
func unquote(b []byte) string {
	s := strings.TrimSpace(string(bytes.Trim(b, `"`)))
	if s == "null" {
		return ""
	}
	return s
}

// ID 是 bigint 主键。雪花 ID 超过 JS 的安全整数范围，因此输出为字符串。
type ID int64

func ParseID(s string) (ID, error) {
	n, err := strconv.ParseInt(strings.TrimSpace(s), 10, 64)
	if err != nil || n <= 0 {
		return 0, fmt.Errorf("无效的ID: %q", s)
	}
	return ID(n), nil
}

func (id ID) String() string { return strconv.FormatInt(int64(id), 10) }

func (id ID) MarshalJSON() ([]byte, error) {
	return []byte(`"` + id.String() + `"`), nil
}

func (id *ID) UnmarshalJSON(b []byte) error {
	s := unquote(b)
	if s == "" {
		*id = 0
		return nil
	}
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return fmt.Errorf("无效的ID: %s", s)
	}
	*id = ID(n)
	return nil
}

// Int 输出为数字，输入兼容 "1" 和 1（页面表单提交的常是字符串）
type Int int

func (i *Int) UnmarshalJSON(b []byte) error {
	s := unquote(b)
	if s == "" {
		*i = 0
		return nil
	}
	n, err := strconv.Atoi(s)
	if err != nil {
		return fmt.Errorf("无效的整数: %s", s)
	}
	*i = Int(n)
	return nil
}

// Money 对应 decimal(10,2)，内部以 0.01 为单位存整数，避免浮点误差。
// 注意 dish/setmeal.price 的数值单位是"分"，购物车和订单的 amount 是"元"。
type Money int64

const maxMoney = 99999999_99

func ParseMoney(s string) (Money, error) {
	if len(s) > 32 {
		return 0, fmt.Errorf("无效的金额")
	}
	f, _, err := big.ParseFloat(s, 10, 128, big.ToNearestEven)
	if err != nil || f.IsInf() {
		return 0, fmt.Errorf("无效的金额: %s", s)
	}
	// 前端 price*100 会产生 1998.9999999999998 这样的值，按两位小数四舍五入
	f.Mul(f, big.NewFloat(100))
	half := big.NewFloat(0.5)
	if f.Sign() < 0 {
		half.Neg(half)
	}
	n, _ := f.Add(f, half).Int64()
	if n > maxMoney || n < -maxMoney {
		return 0, fmt.Errorf("金额超出范围: %s", s)
	}
	return Money(n), nil
}

// CentsToYuan 把以分为单位的数值换算成元，四舍五入到两位小数
func (m Money) CentsToYuan() Money { return (m + 50) / 100 }

func (m Money) String() string {
	sign := ""
	if m < 0 {
		sign, m = "-", -m
	}
	return fmt.Sprintf("%s%d.%02d", sign, m/100, m%100)
}

func (m Money) MarshalJSON() ([]byte, error) { return []byte(m.String()), nil }

func (m *Money) UnmarshalJSON(b []byte) error {
	s := unquote(b)
	if s == "" {
		*m = 0
		return nil
	}
	v, err := ParseMoney(s)
	if err == nil {
		*m = v
	}
	return err
}

func (m Money) Value() (driver.Value, error) { return m.String(), nil }

func (m *Money) Scan(v any) error {
	var s string
	switch x := v.(type) {
	case nil:
		*m = 0
		return nil
	case []byte:
		s = string(x)
	case string:
		s = x
	default:
		s = fmt.Sprint(x)
	}
	parsed, err := ParseMoney(s)
	if err == nil {
		*m = parsed
	}
	return err
}

const timeLayout = "2006-01-02 15:04:05"

// Time 以 "yyyy-MM-dd HH:mm:ss" 格式输出
type Time struct{ time.Time }

func Now() Time { return Time{time.Now().Truncate(time.Second)} }

func (t Time) MarshalJSON() ([]byte, error) {
	if t.IsZero() {
		return []byte("null"), nil
	}
	return []byte(`"` + t.Format(timeLayout) + `"`), nil
}

func (t *Time) UnmarshalJSON(b []byte) error {
	s := unquote(b)
	if s == "" {
		t.Time = time.Time{}
		return nil
	}
	v, err := time.ParseInLocation(timeLayout, s, time.Local)
	if err != nil {
		v, err = time.Parse(time.RFC3339, s)
	}
	if err != nil {
		return fmt.Errorf("无效的时间: %s", s)
	}
	t.Time = v
	return nil
}

func (t Time) Value() (driver.Value, error) {
	if t.IsZero() {
		return nil, nil
	}
	return t.Time, nil
}

func (t *Time) Scan(v any) error {
	switch x := v.(type) {
	case nil:
		t.Time = time.Time{}
	case time.Time:
		t.Time = x
	default:
		return fmt.Errorf("无法将 %T 转换为时间", v)
	}
	return nil
}
