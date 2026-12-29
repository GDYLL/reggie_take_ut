package handler

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"io"
	"net/http"
	"os"
	"path/filepath"

	"reggie_take_ut/internal/global"
)

type CommonController struct{}

const maxImage = 2 << 20 // 与页面提示的 2MB 一致

var imageExt = map[string]string{"image/png": ".png", "image/jpeg": ".jpg"}

// Upload 保存图片并返回文件名。类型按内容判断，不信任客户端给的文件名。
func (CommonController) Upload(w http.ResponseWriter, r *http.Request) (any, error) {
	r.Body = http.MaxBytesReader(w, r.Body, maxImage+maxBody)
	file, _, err := r.FormFile("file")
	if err != nil {
		return nil, fail("请选择不超过 2MB 的图片")
	}
	defer r.MultipartForm.RemoveAll()
	defer file.Close()

	data, err := io.ReadAll(io.LimitReader(file, maxImage+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxImage {
		return nil, fail("请选择不超过 2MB 的图片")
	}
	ext, ok := imageExt[http.DetectContentType(data)]
	if !ok {
		return nil, fail("上传图片只支持 png、jpeg、jpg 格式")
	}

	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return nil, err
	}
	name := hex.EncodeToString(buf) + ext
	if err := os.MkdirAll(global.ImageDir, 0o755); err != nil {
		return nil, err
	}
	return name, os.WriteFile(filepath.Join(global.ImageDir, name), data, 0o644)
}

// Download 输出图片。只接受纯文件名，防止用 ../ 读取目录外的文件。
func (CommonController) Download(w http.ResponseWriter, r *http.Request) {
	name := r.URL.Query().Get("name")
	if name == "" || name[0] == '.' || filepath.Base(name) != name || bytes.ContainsAny([]byte(name), `\/`) {
		http.NotFound(w, r)
		return
	}
	http.ServeFile(w, r, filepath.Join(global.ImageDir, name))
}
