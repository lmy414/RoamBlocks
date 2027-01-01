package main

import (
	"context"
	"crypto/ed25519"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/lmy414/RoamBlocks/apps/desktop/internal/desktopupdate"
)

// Inject the same release verification key into both the console build tool
// and the Windows GUI installer stub. Never inject private material.
var releasePublicKey string

const keyPrefix = "MIO_RELEASE_ED25519_V1:"

func main() {
	args := os.Args[1:]
	cli := len(args) > 0 && (args[0] == "sign" || args[0] == "build" || args[0] == "verify" || args[0] == "--help" || args[0] == "-h")
	if cli && (args[0] == "--help" || args[0] == "-h") {
		fmt.Println("mio-setup sign --zip --key-file --version --commit --notes-file --out\nmio-setup build --stub --manifest --zip --out\nmio-setup verify --manifest --zip")
		return
	}
	key, err := desktopupdate.ParsePublicKey(strings.TrimPrefix(releasePublicKey, keyPrefix))
	if !strings.HasPrefix(releasePublicKey, keyPrefix) {
		err = desktopupdate.ErrSignature
	}
	if err == nil {
		if cli {
			err = buildCommand(args, key)
		} else {
			err = runtimeCommand(args, key)
		}
	}
	if err != nil {
		if cli {
			fmt.Fprintln(os.Stderr, err)
		} else {
			showError(err)
		}
		os.Exit(1)
	}
}

func buildCommand(args []string, key ed25519.PublicKey) error {
	flags := flag.NewFlagSet(args[0], flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	zipPath := flags.String("zip", "", "")
	var manifest, stub, keyFile, version, commit, notes, out *string
	switch args[0] {
	case "sign":
		keyFile = flags.String("key-file", "", "")
		version = flags.String("version", "", "")
		commit = flags.String("commit", "", "")
		notes = flags.String("notes-file", "", "")
		out = flags.String("out", "", "")
	case "build":
		stub = flags.String("stub", "", "")
		out = flags.String("out", "", "")
		manifest = flags.String("manifest", "", "")
	case "verify":
		manifest = flags.String("manifest", "", "")
	default:
		return errors.New("未知构建命令")
	}
	if err := flags.Parse(args[1:]); err != nil || flags.NArg() != 0 {
		return errors.New("构建参数无效，请查看 --help")
	}
	required := true
	flags.VisitAll(func(f *flag.Flag) {
		if f.Value.String() == "" {
			required = false
		}
	})
	if !required {
		return errors.New("缺少构建参数，请查看 --help")
	}
	if stub != nil {
		return buildBundle(*stub, *manifest, *zipPath, *out, releasePublicKey, key)
	}
	zip, err := os.Open(*zipPath)
	if err != nil {
		return err
	}
	defer zip.Close()
	ctx := context.Background()
	if args[0] == "verify" {
		r, e := openRelease(*manifest, key)
		if e != nil {
			return e
		}
		return desktopupdate.VerifyArchive(ctx, zip, r, key)
	}
	secret, err := readKey(*keyFile)
	if err != nil {
		return err
	}
	defer clear(secret)
	pub := secret.Public().(ed25519.PublicKey)
	if !pub.Equal(key) {
		return errors.New("签名密钥与构建内置公钥不匹配")
	}
	lines, err := readSmall(*notes, desktopupdate.MaxNotes)
	if err != nil {
		return err
	}
	r, err := desktopupdate.SignArchive(ctx, zip, *version, *commit, string(lines), secret)
	if err != nil {
		return err
	}
	return output(*out, func(f *os.File) error { return json.NewEncoder(f).Encode(r) })
}

func readSmall(path string, limit int64) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(b)) > limit {
		return nil, errors.New("输入文件过大")
	}
	return b, nil
}

func readKey(path string) (ed25519.PrivateKey, error) {
	invalid := errors.New("无法读取 Ed25519 签名密钥文件")
	b, err := readSmall(path, 4096)
	if err != nil {
		return nil, invalid
	}
	defer clear(b)
	if block, rest := pem.Decode(b); block != nil {
		defer clear(block.Bytes)
		if block.Type != "PRIVATE KEY" || len(strings.TrimSpace(string(rest))) != 0 {
			return nil, invalid
		}
		key, err := x509.ParsePKCS8PrivateKey(block.Bytes)
		if err != nil {
			return nil, invalid
		}
		if secret, ok := key.(ed25519.PrivateKey); ok {
			return secret, nil
		}
		return nil, invalid
	}
	raw, err := base64.StdEncoding.Strict().DecodeString(strings.TrimSpace(string(b)))
	defer clear(raw)
	if err != nil {
		return nil, invalid
	}
	if len(raw) == ed25519.SeedSize || len(raw) == ed25519.PrivateKeySize {
		key := ed25519.NewKeyFromSeed(raw[:ed25519.SeedSize])
		if len(raw) == ed25519.PrivateKeySize && !key.Equal(ed25519.PrivateKey(raw)) {
			clear(key)
			return nil, invalid
		}
		return key, nil
	}
	return nil, invalid
}
