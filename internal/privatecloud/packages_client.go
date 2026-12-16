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
