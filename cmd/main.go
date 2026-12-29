package main

import (
	"log"
	"net/http"
	"time"

	"github.com/spf13/viper"

	"reggie_take_ut/config"
	"reggie_take_ut/internal/router"
)

func main() {
	if err := config.InitConfig(); err != nil {
		log.Fatal(err)
	}
	srv := &http.Server{
		Addr:              ":" + viper.GetString("server.port"),
		Handler:           router.New(),
		ReadHeaderTimeout: 10 * time.Second,
	}
	log.Printf("管理端 http://localhost%s/backend/page/login/login.html", srv.Addr)
	log.Printf("移动端 http://localhost%s/front/page/login.html", srv.Addr)
	log.Fatal(srv.ListenAndServe())
}
