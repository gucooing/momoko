// client-hook 把一个目录里的 Hook 文件打成一个 Hook 包（.mhook，格式见 pkg/clientpack：头部加各文件的原始字节，不压缩），
// 上传给 Momoko。启动器和安卓 Hook 的构建脚本调它；加密由 Momoko 在上传后做，这里不加密。
//
//	client-hook -game overfield -platform android -client 1.1.12 -version 2026.12.10.213045 -out overfield-android.mhook <文件目录>
package main

import (
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"momoko/pkg/clientpack"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "错误："+err.Error())
		os.Exit(1)
	}
}

func run() error {
	game := flag.String("game", "", "游戏 ID，与 Momoko 的游戏适配器 ID 相同")
	platform := flag.String("platform", "", "windows 或 android")
	client := flag.String("client", "", "对应的游戏客户端版本（游戏自己的版本号，如 1.1.12）")
	version := flag.String("version", "", "给人看的 Hook 版本号")
	out := flag.String("out", "", "输出的 Hook 包（.mhook）")
	flag.Parse()
	if flag.NArg() != 1 || *out == "" {
		return errors.New("用法：client-hook -game <游戏> -platform <windows|android> -client <游戏客户端版本> -version <版本> -out <包> <文件目录>")
	}
	files, err := collect(flag.Arg(0))
	if err != nil {
		return err
	}
	data, err := clientpack.Pack(clientpack.Manifest{Game: *game, Platform: *platform, Client: *client, Version: *version}, files)
	if err != nil {
		return err
	}
	if err := os.WriteFile(*out, data, 0o644); err != nil {
		return err
	}
	fmt.Printf("已写入 %s（%d 个文件，%d 字节）\n", *out, len(files), len(data))
	return nil
}

// collect 目录里的全部文件，名称是相对目录的路径（/ 分隔）。
func collect(root string) ([]clientpack.File, error) {
	var files []clientpack.File
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		if !d.Type().IsRegular() {
			return fmt.Errorf("%s 不是普通文件", p)
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return err
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		files = append(files, clientpack.File{Name: strings.ReplaceAll(rel, "\\", "/"), Data: data})
		return nil
	})
	return files, err
}
