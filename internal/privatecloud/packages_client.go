package privatecloud

import (
	"context"
	"errors"
	"github.com/Markio520/Cloudy-Music/internal/sourcepack"
)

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
	if err := d.post(ctx, "packages", map[string]string{"ID": id}, &data); err != nil {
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
