package privatecloud

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/Markio520/Cloudy-Music/internal/sourcepack"
)

// PackageSourceInfo describes one declared source inside a signed package so
// a device can review version, origin and permissions before downloading it.
type PackageSourceInfo struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Origin      string   `json:"origin"`
	Permissions []string `json:"permissions"`
	Codecs      []string `json:"codecs,omitempty"`
}

// PackageInfo is the server-side summary of one valid signed package file.
// The file itself is still downloaded and verified by the client; this only
// lets the device show what is available before asking the user to confirm.
type PackageInfo struct {
	ID          string              `json:"id"`
	Format      int                 `json:"format"`
	Version     string              `json:"version"`
	MinClient   string              `json:"minClient"`
	Size        int64               `json:"size"`
	SHA256      string              `json:"sha256"`
	Fingerprint string              `json:"fingerprint"`
	Sources     []PackageSourceInfo `json:"sources"`
}

// ErrWorkersBusy means that the server has no worker free for a sync or a
// download right now. Unlike ErrServerBusy it is not about signing in.
var ErrWorkersBusy = errors.New("服务器正忙，请稍后重试")

// workersBusy tells writeBusy from a gateway whose server is down.
func workersBusy(res *http.Response) bool {
	return res.StatusCode == http.StatusServiceUnavailable && res.Header.Get("Retry-After") != ""
}

var busyRetryWait, busyRetryFor = 3 * time.Second, 40 * time.Second

// retryBusy repeats a download while the server serves others, as happens when
// a family updates at the same time.
func retryBusy(ctx context.Context, do func() error) error {
	stop := time.Now().Add(busyRetryFor)
	if until, ok := ctx.Deadline(); ok && until.Add(-2*busyRetryWait).Before(stop) {
		stop = until.Add(-2 * busyRetryWait)
	}
	for {
		err := do()
		if !errors.Is(err, ErrWorkersBusy) || time.Now().After(stop) {
			return err
		}
		select {
		case <-time.After(busyRetryWait):
		case <-ctx.Done():
			return err
		}
	}
}

func (d Device) Packages(ctx context.Context) ([]string, error) {
	var names []string
	err := d.post(ctx, "packages", struct{}{}, &names)
	return names, err
}
func (d Device) Package(ctx context.Context, id string) (sourcepack.Preview, error) {
	var data []byte
	if id == "" {
		return sourcepack.Preview{}, errors.New("缺少音源包标识")
	}
	err := retryBusy(ctx, func() error { return d.post(ctx, "packages", map[string]string{"ID": id}, &data) })
	if err != nil {
		return sourcepack.Preview{}, err
	}
	p, err := sourcepack.Parse(data)
	if err != nil || p.ID != id {
		return sourcepack.Preview{}, errors.New("私人云音源包校验失败")
	}
	return p, nil
}

// PackageInfos lists version, origin and permissions of every valid signed
// package on the server so the device can show them before downloading. An
// older server without /v1/package-info yields ErrUnsupported; callers then
// fall back to Packages and show bare IDs.
func (d Device) PackageInfos(ctx context.Context) ([]PackageInfo, error) {
	var infos []PackageInfo
	status, err := d.postStatus(ctx, "package-info", struct{}{}, &infos)
	if status == 404 {
		return nil, ErrUnsupported
	}
	if err != nil {
		return nil, err
	}
	if len(infos) > 256 {
		return nil, errors.New("音源包列表异常")
	}
	return infos, nil
}
