// Command migrate-library imports an offline copy into a fresh profile only.
package main

import (
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"

	_ "modernc.org/sqlite"
)

func main() {
	src := flag.String("copy", "", "旧版 library.sqlite 的离线副本文件")
	dest := flag.String("dest", "", "新配置目录")
	apply := flag.Bool("apply", false, "生成净化备份并安装到空目标")
	undo := flag.Bool("undo", false, "撤销尚未修改的迁移，保留备份")
	flag.Parse()
	if flag.NArg() != 0 || *src == "" || *dest == "" || *apply && *undo {
		flag.Usage()
		os.Exit(2)
	}
	if err := run(*src, *dest, *apply, *undo); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// Deliberately omit all service identifiers, URLs, lyrics and unknown JSON fields.
type nameOnly struct {
	Name string `json:"name"`
}
type localTrack struct {
	ID       int64      `json:"id"`
	Name     string     `json:"name"`
	Artists  []nameOnly `json:"ar"`
	Album    nameOnly   `json:"al"`
	Duration int64      `json:"dt"`
	Path     string     `json:"localPath"`
}

func localFile(path string) bool {
	return len(path) > 3 && ((path[0] >= 'A' && path[0] <= 'Z') || (path[0] >= 'a' && path[0] <= 'z')) && path[1] == ':' && (path[2] == '\\' || path[2] == '/') && !strings.ContainsAny(path[3:], ":?*\x00\r\n")
}

func validText(s string) bool {
	if !utf8.ValidString(s) {
		return false
	}
	if strings.IndexFunc(s, func(r rune) bool { return unicode.IsControl(r) || unicode.In(r, unicode.Bidi_Control) }) >= 0 {
		return false
	}
	lower := strings.ToLower(s)
	return !strings.Contains(lower, "://") && !strings.Contains(lower, `\\`) && !strings.Contains(lower, "token=") && !strings.Contains(lower, "bearer ")
}

const schema = `
PRAGMA foreign_keys=ON;
CREATE TABLE playlists(id INTEGER PRIMARY KEY AUTOINCREMENT,name TEXT NOT NULL);
CREATE TABLE entries(seq INTEGER PRIMARY KEY,playlist INTEGER NOT NULL REFERENCES playlists(id) ON DELETE CASCADE,
 track_key TEXT NOT NULL,track BLOB NOT NULL,UNIQUE(playlist,track_key));
CREATE INDEX playlist_order ON entries(playlist,seq);`

type report struct{ lists, likes, recent, songs, skipped int }

func rebuild(src, dst *sql.DB) (report, error) {
	var r report
	// Enable foreign_keys outside the transaction (SQLite ignores PRAGMA foreign_keys inside a tx).
	if _, err := dst.Exec("PRAGMA foreign_keys=ON;"); err != nil {
		return r, err
	}
	for _, table := range []string{"playlists", "entries"} {
		var n int
		if err := src.QueryRow("SELECT count(*) FROM pragma_table_list WHERE schema='main' AND type='table' AND name=?", table).Scan(&n); err != nil || n != 1 {
			return r, errors.New("不支持的曲库结构")
		}
	}
	tx, err := dst.Begin()
	if err != nil {
		return r, err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(schema); err != nil {
		return r, err
	}
	lists, err := src.Query("SELECT id,name FROM playlists ORDER BY id")
	if err != nil {
		return r, err
	}
	defer lists.Close()
	builtins := 0
	for lists.Next() {
		var id int64
		var name string
		if err := lists.Scan(&id, &name); err != nil {
			return r, err
		}
		switch id {
		case -1:
			builtins++
			name = "我喜欢的音乐"
		case -2:
			builtins++
			name = "最近播放"
		default:
			if id <= 0 || !validText(name) {
				return r, errors.New("歌单编号或名称异常")
			}
			r.lists++
		}
		if _, err := tx.Exec("INSERT INTO playlists VALUES(?,?)", id, name); err != nil {
			return r, err
		}
	}
	if err := lists.Err(); err != nil {
		return r, err
	}
	if builtins != 2 {
		return r, errors.New("缺少收藏或最近播放列表")
	}
	rows, err := src.Query("SELECT seq,playlist,track FROM entries ORDER BY seq")
	if err != nil {
		return r, err
	}
	defer rows.Close()
	for rows.Next() {
		var seq, pl int64
		var b []byte
		if err := rows.Scan(&seq, &pl, &b); err != nil {
			return r, err
		}
		var t localTrack
		if json.Unmarshal(b, &t) != nil {
			return r, errors.New("曲目记录损坏")
		}
		safe := localFile(t.Path) && validText(t.Name) && validText(t.Album.Name)
		for _, a := range t.Artists {
			safe = safe && validText(a.Name)
		}
		if !safe {
			r.skipped++
			continue
		}
		key := fmt.Sprintf("%d/0", t.ID)
		if t.ID == 0 {
			key = "file:" + t.Path
		}
		clean, err := json.Marshal(t)
		if err != nil {
			return r, err
		}
		if _, err := tx.Exec("INSERT INTO entries VALUES(?,?,?,?)", seq, pl, key, clean); err != nil {
			return r, err
		}
		switch pl {
		case -1:
			r.likes++
		case -2:
			r.recent++
		default:
			r.songs++
		}
	}
	if err := rows.Err(); err != nil {
		return r, err
	}
	if err := tx.Commit(); err != nil {
		return r, err
	}
	return r, nil
}

func absent(path string) error {
	if _, err := os.Lstat(path); os.IsNotExist(err) {
		return nil
	} else if err != nil {
		return err
	}
	return fmt.Errorf("%s 已存在，拒绝覆盖", filepath.Base(path))
}

func digest(path string) (string, error) {
	st, err := os.Lstat(path)
	if err != nil {
		return "", err
	}
	if !st.Mode().IsRegular() {
		return "", errors.New("需要普通文件")
	}
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	_, err = io.Copy(h, f)
	return fmt.Sprintf("%x", h.Sum(nil)), err
}

func run(src, dir string, apply, undo bool) error {
	if src == "" || dir == "" || apply && undo {
		return errors.New("需要指定副本和目标，执行与撤销不能同时使用")
	}
	src, err := filepath.Abs(src)
	if err != nil {
		return err
	}
	dir, err = filepath.Abs(dir)
	if err != nil {
		return err
	}
	if strings.HasPrefix(filepath.ToSlash(src), "//") || strings.HasPrefix(filepath.ToSlash(dir), "//") {
		return errors.New("请使用本机磁盘上的副本和目标目录")
	}
	target := filepath.Join(dir, "library.sqlite")
	if strings.EqualFold(filepath.Dir(src), dir) {
		return errors.New("请分开副本与目标目录")
	}
	for _, path := range []string{src, target} {
		for _, s := range []string{"-wal", "-shm", "-journal"} {
			if err := absent(path + s); err != nil {
				return err
			}
		}
	}
	id, err := digest(src)
	if err != nil {
		return err
	}
	backup := filepath.Join(dir, "library-"+id+".backup.sqlite")
	if undo {
		want, err := digest(backup)
		if err != nil {
			return err
		}
		got, err := digest(target)
		if err != nil {
			return err
		}
		if got != want {
			return errors.New("曲库已经变化，拒绝撤销")
		}
		// Keep the original bytes even if another writer raced the hash check.
		archive, err := os.MkdirTemp(dir, "undo-*")
		if err != nil {
			return err
		}
		if err := os.Rename(target, filepath.Join(archive, "library.sqlite")); err != nil {
			return err
		}
		fmt.Println("已撤销，保留净化备份，原文件移至", filepath.Base(archive))
		return nil
	}
	if err := absent(target); err != nil {
		return err
	}
	path := filepath.ToSlash(src)
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	u := url.URL{Scheme: "file", Path: path, RawQuery: "mode=ro&immutable=1"}
	in, err := sql.Open("sqlite", u.String())
	if err != nil {
		return err
	}
	defer in.Close()
	in.SetMaxOpenConns(1)
	if _, err := in.Exec("PRAGMA trusted_schema=OFF; PRAGMA query_only=ON"); err != nil {
		return err
	}
	out, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		return err
	}
	defer out.Close()
	out.SetMaxOpenConns(1)
	r, err := rebuild(in, out)
	if err != nil {
		return err
	}
	fmt.Printf("收藏 %d 条，最近播放 %d 条，自建歌单 %d 个（%d 条），跳过 %d 条\n", r.likes, r.recent, r.lists, r.songs, r.skipped)
	if !apply {
		fmt.Println("仅预览，未写入")
		return nil
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	temp, err := os.CreateTemp(dir, ".migrate-*.sqlite")
	if err != nil {
		return err
	}
	defer os.Remove(temp.Name())
	if err := temp.Close(); err != nil {
		return err
	}
	if _, err := out.Exec("VACUUM INTO ?", temp.Name()); err != nil {
		return err
	}
	if err := saveBackup(temp.Name(), backup); err != nil {
		return err
	}
	// Hard-link publication is atomic and cannot replace a concurrently created library.
	if err := os.Link(temp.Name(), target); err != nil {
		return err
	}
	fmt.Println("迁移完成，独立备份", filepath.Base(backup))
	return nil
}

func saveBackup(source, backup string) error {
	f, err := os.Open(source)
	if err != nil {
		return err
	}
	defer f.Close()
	// Written beside it first: ended halfway, half a backup must not take the name.
	b, err := os.CreateTemp(filepath.Dir(backup), ".migrate-library-*")
	if err != nil {
		return err
	}
	defer os.Remove(b.Name())
	_, err = io.Copy(b, f)
	if err == nil {
		err = b.Sync()
	}
	if closeErr := b.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	if err = os.Link(b.Name(), backup); os.IsExist(err) {
		want, e := digest(source)
		got, e2 := digest(backup)
		if e != nil || e2 != nil || got != want {
			return errors.New("已有备份不一致，拒绝覆盖")
		}
		return nil
	}
	return err
}
