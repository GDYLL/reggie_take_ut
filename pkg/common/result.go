package common

import (
	"encoding/json"
	"log"
	"net/http"
)

// R 返回结果结构体
type R struct {
	Code int    `json:"code"` // 编码：1成功，0和其它数字为失败
	Msg  string `json:"msg"`  // 错误信息
	Data any    `json:"data"` // 数据
}

// NotLogin 是前端 request.js 识别的未登录标记，匹配后会跳转登录页
const NotLogin = "未登录"

func Success(w http.ResponseWriter, data any) { write(w, R{Code: 1, Msg: "success", Data: data}) }

// Error 返回业务错误。HTTP 状态保持 200，前端才会显示 msg 而不是"系统接口异常"。
func Error(w http.ResponseWriter, msg string) { write(w, R{Code: 0, Msg: msg}) }

func write(w http.ResponseWriter, body R) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	if err := json.NewEncoder(w).Encode(body); err != nil {
		log.Printf("写入响应失败: %v", err)
	}
}
