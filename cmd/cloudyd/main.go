// cloudyd serves one private library behind a local HTTPS reverse proxy.
package main

import (
	"flag"
	"fmt"
	"github.com/Markio520/Cloudy-Music/internal/privatecloud"
	"log"
	"os"
	"os/signal"
	"path/filepath"
)

func main() {
	dir := flag.String("dir", "", "专用数据目录")
	addr := flag.String("listen", "127.0.0.1:19763", "回环监听地址")
	base := flag.String("base", "", "外部 HTTPS 地址")
	invite := flag.Bool("invite", false, "生成五分钟有效的单次配对链接并写入数据目录")
	backup := flag.Bool("backup", false, "备份服务器数据后退出")
	devices := flag.Bool("devices", false, "列出设备授权指纹后退出")
	revoke := flag.String("revoke", "", "撤销设备指纹后退出")
	flag.Parse()
	if *dir == "" {
		log.Fatal("请指定 -dir")
	}
	if *backup || *devices || *revoke != "" {
		*addr = "127.0.0.1:0"
	}
	srv, err := privatecloud.Start(*dir, *addr, *base)
	if err != nil {
		log.Fatal(err)
	}
	defer srv.Close()
	switch {
	case *backup:
		path, err := srv.Backup()
		if err != nil {
			log.Fatal(err)
		}
		fmt.Println(path)
		return
	case *devices:
		ids, err := srv.Devices()
		if err != nil {
			log.Fatal(err)
		}
		for _, id := range ids {
			fmt.Println(id)
		}
		return
	case *revoke != "":
		if err := srv.Revoke(*revoke); err != nil {
			log.Fatal(err)
		}
		return
	}
	if *invite {
		text, err := srv.Invite()
		if err != nil {
			log.Fatal(err)
		}
		file := filepath.Join(*dir, "invite.txt")
		if err = os.WriteFile(file, []byte(text), 0600); err != nil {
			log.Fatal(err)
		}
		defer os.Remove(file)
		fmt.Println("单次配对链接已写入", file)
	}
	fmt.Println("私人云已启动", *addr)
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt)
	<-stop
}
