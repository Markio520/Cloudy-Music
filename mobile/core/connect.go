package core

import (
	"errors"
	"net"
	"net/url"
	"strings"

	"github.com/Markio520/Cloudy-Music/internal/privatecloud"
)

// connectAdvice says what to do about a connection that failed on a phone,
// where the address of "this computer" is the phone itself.
func connectAdvice(link string, err error) error {
	u, parseErr := url.Parse(strings.TrimSpace(link))
	local := false
	if parseErr == nil {
		ip := net.ParseIP(u.Hostname())
		local = u.Hostname() == "localhost" || ip != nil && ip.IsLoopback()
	}
	switch {
	case local && errors.Is(err, privatecloud.ErrUnreachable):
		return errors.New("这是电脑的本机地址，手机连不上。请在电脑端开启局域网访问后重新扫码")
	case errors.Is(err, privatecloud.ErrAddress):
		return errors.New("不支持 http 地址。请扫描电脑端的 https 二维码")
	case errors.Is(err, privatecloud.ErrCertificate):
		return errors.New("证书与二维码不符。请在电脑端重新生成二维码后扫描")
	case errors.Is(err, privatecloud.ErrUntrusted):
		return errors.New("服务器证书不受信任。局域网连接请扫描电脑端的二维码")
	case err != nil && err.Error() == privatecloud.ErrUnreachable.Error():
		return errors.New("连不上服务器。请检查网络和服务器地址")
	}
	return err
}
