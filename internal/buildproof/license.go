package buildproof

import (
	"bytes"
	"fmt"
	"os"
)

// ServerLicense combines the two committed documents verbatim so standalone
// exports retain attribution without changing the six-file Server layout.
func ServerLicense(root string) ([]byte, error) {
	dir, err := os.OpenRoot(root)
	if err != nil {
		return nil, err
	}
	defer dir.Close()
	read := func(name string) ([]byte, error) {
		info, err := dir.Lstat(name)
		if err != nil {
			return nil, err
		}
		if !info.Mode().IsRegular() {
			return nil, fmt.Errorf("invalid license file %s", name)
		}
		data, err := dir.ReadFile(name)
		if err != nil {
			return nil, err
		}
		if len(bytes.TrimSpace(data)) == 0 {
			return nil, fmt.Errorf("empty license file %s", name)
		}
		return data, nil
	}
	license, err := read("LICENSE")
	if err != nil {
		return nil, err
	}
	credits, err := read("resources/licenses/credits.md")
	if err != nil {
		return nil, err
	}
	const note = "\n\n---\n\nCloudy Server · 第三方声明\n\n以下原样附上 Cloudy Music 的署名与许可说明（resources/licenses/credits.md），其中也包含仅供播放器使用的依赖。文中的相对链接指向项目源码。\n\n"
	return append(append(license, note...), credits...), nil
}
