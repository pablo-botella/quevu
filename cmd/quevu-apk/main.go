// Command quevu-apk builds a program with a quevu window into an Android
// package, ready to install:
//
//	quevu-apk -id com.example.shop -name Shop -o shop.apk ./cmd/shop
//
// It needs the Android SDK with a platform, the build tools and the NDK
// (-sdk, or ANDROID_HOME) and a Java (JAVA_HOME). It needs no Gradle and
// no Android Studio. Without -key the package is signed with a key for
// trials, made the first time, that is good for nothing but that.
package main

import (
	"archive/zip"
	"flag"
	"fmt"
	"html"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"

	"github.com/pablo-botella/quevu/qui/android"
)

const minSDK = 26

var abis = map[string][2]string{
	"arm64": {"arm64-v8a", "aarch64-linux-android"},
	"amd64": {"x86_64", "x86_64-linux-android"},
}

func main() {
	id := flag.String("id", "com.example.quevu", "identifier of the application")
	name := flag.String("name", "quevu", "name under its icon")
	version := flag.Int("version", 1, "number of the version; each update needs a greater one")
	out := flag.String("o", "app.apk", "file to write")
	arch := flag.String("arch", "arm64", "processors, with commas: arm64, amd64 (the emulator)")
	sdk := flag.String("sdk", os.Getenv("ANDROID_HOME"), "folder of the Android SDK")
	background := flag.String("background", "", "lets the program run without a screen, if the user agrees (package qandroid); says what for")
	key := flag.String("key", "", "keystore to sign with; its password is read from QUEVU_APK_PASS")
	flag.Parse()
	if flag.NArg() != 1 || *sdk == "" {
		flag.Usage()
		os.Exit(2)
	}
	if err := build(*id, *name, *version, *out, *arch, *sdk, *key, *background, flag.Arg(0)); err != nil {
		fmt.Fprintln(os.Stderr, "quevu-apk:", err)
		os.Exit(1)
	}
}

func build(id, name string, version int, out, arch, sdk, key, background, pkg string) error {
	tools, err := newest(filepath.Join(sdk, "build-tools"))
	if err != nil {
		return err
	}
	platform, err := newest(filepath.Join(sdk, "platforms"))
	if err != nil {
		return err
	}
	ndk, err := newest(filepath.Join(sdk, "ndk"))
	if err != nil {
		return err
	}
	tmp, err := os.MkdirTemp("", "quevu-apk")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)

	// The program, as the library the screen loads: one for each processor.
	host := map[string]string{"windows": "windows-x86_64", "linux": "linux-x86_64", "darwin": "darwin-x86_64"}[runtime.GOOS]
	clang := filepath.Join(ndk, "toolchains", "llvm", "prebuilt", host, "bin", exe("clang"))
	files := map[string]string{}
	for _, a := range strings.Split(arch, ",") {
		abi, ok := abis[a]
		if !ok {
			return fmt.Errorf("no such processor: %q", a)
		}
		so := filepath.Join(tmp, a, "libquevu.so")
		cmd := exec.Command("go", "build", "-buildmode=c-shared", "-trimpath",
			"-ldflags", "-s -w -extldflags=-Wl,-soname,libquevu.so,-z,max-page-size=16384", "-o", so, pkg)
		cmd.Env = append(os.Environ(), "CGO_ENABLED=1", "GOOS=android", "GOARCH="+a,
			fmt.Sprintf("CC=%s --target=%s%d", clang, abi[1], minSDK))
		if err := run(cmd); err != nil {
			return err
		}
		files["lib/"+abi[0]+"/libquevu.so"] = so
	}

	manifest := filepath.Join(tmp, "AndroidManifest.xml")
	if err := os.WriteFile(manifest, []byte(manifestOf(id, name, background)), 0o600); err != nil {
		return err
	}
	base := filepath.Join(tmp, "base.apk")
	if err := run(exec.Command(filepath.Join(tools, exe("aapt2")), "link", "-o", base, "--manifest", manifest,
		"-I", filepath.Join(platform, "android.jar"), "--min-sdk-version", strconv.Itoa(minSDK),
		"--target-sdk-version", "36", "--version-code", strconv.Itoa(version), "--version-name", strconv.Itoa(version))); err != nil {
		return err
	}
	full := filepath.Join(tmp, "full.apk")
	if err := pack(base, full, files); err != nil {
		return err
	}
	if err := run(exec.Command(filepath.Join(tools, exe("zipalign")), "-f", "-P", "16", "4", full, out)); err != nil {
		return err
	}

	// Signing.
	java := filepath.Join(os.Getenv("JAVA_HOME"), "bin", exe("java"))
	if os.Getenv("JAVA_HOME") == "" {
		java = "java"
	}
	pass := os.Getenv("QUEVU_APK_PASS")
	if key == "" {
		if key, err = trialKey(java); err != nil {
			return err
		}
		pass = "android"
	}
	sign := exec.Command(java, "-jar", filepath.Join(tools, "lib", "apksigner.jar"), "sign", "--v4-signing-enabled", "false",
		"--ks", key, "--ks-pass", "env:QUEVU_APK_PASS", out)
	sign.Env = append(os.Environ(), "QUEVU_APK_PASS="+pass)
	return run(sign)
}

// manifestOf writes the manifest. What runs without a screen is in it only
// when asked for: a package that does not need it does not say it may.
func manifestOf(id, name, background string) string {
	permissions, service := "", ""
	if background != "" {
		permissions = `
  <uses-permission android:name="android.permission.FOREGROUND_SERVICE"/>
  <uses-permission android:name="android.permission.FOREGROUND_SERVICE_SPECIAL_USE"/>
  <uses-permission android:name="android.permission.POST_NOTIFICATIONS"/>
  <uses-permission android:name="android.permission.WAKE_LOCK"/>`
		service = fmt.Sprintf(`
    <service android:name="com.quevu.Background" android:exported="false" android:foregroundServiceType="specialUse">
      <property android:name="android.app.PROPERTY_SPECIAL_USE_FGS_SUBTYPE" android:value="%s"/>
    </service>`, html.EscapeString(background))
	}
	return fmt.Sprintf(`<?xml version="1.0" encoding="utf-8"?>
<manifest xmlns:android="http://schemas.android.com/apk/res/android" package="%s">
  <uses-permission android:name="android.permission.INTERNET"/>%s
  <application android:label="%s" android:allowBackup="false" android:hasCode="true"
      android:enableOnBackInvokedCallback="true">
    <activity android:name="com.quevu.Screen" android:exported="true" android:launchMode="singleTask">
      <intent-filter>
        <action android:name="android.intent.action.MAIN"/>
        <category android:name="android.intent.category.LAUNCHER"/>
      </intent-filter>
    </activity>%s
  </application>
</manifest>
`, html.EscapeString(id), permissions, html.EscapeString(name), service)
}

// pack adds the code to the package the resources came in. The libraries
// go uncompressed: Android maps them from the package as they are.
func pack(base, full string, files map[string]string) error {
	in, err := zip.OpenReader(base)
	if err != nil {
		return err
	}
	defer in.Close()
	f, err := os.Create(full)
	if err != nil {
		return err
	}
	defer f.Close()
	w := zip.NewWriter(f)
	for _, e := range in.File {
		if err := w.Copy(e); err != nil {
			return err
		}
	}
	dex, err := w.Create("classes.dex")
	if err != nil {
		return err
	}
	if _, err := dex.Write(android.Classes); err != nil {
		return err
	}
	for name, path := range files {
		so, err := os.Open(path)
		if err != nil {
			return err
		}
		e, err := w.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Store})
		if err == nil {
			_, err = io.Copy(e, so)
		}
		so.Close()
		if err != nil {
			return err
		}
	}
	if err := w.Close(); err != nil {
		return err
	}
	return f.Close()
}

func trialKey(java string) (string, error) {
	dir, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	key := filepath.Join(dir, "quevu-apk", "trial.keystore")
	if _, err := os.Stat(key); err == nil {
		return key, nil
	}
	if err := os.MkdirAll(filepath.Dir(key), 0o700); err != nil {
		return "", err
	}
	tool := filepath.Join(filepath.Dir(java), exe("keytool"))
	return key, run(exec.Command(tool, "-genkeypair", "-keystore", key, "-storepass", "android", "-keypass", "android",
		"-alias", "trial", "-keyalg", "RSA", "-keysize", "2048", "-validity", "10000", "-dname", "CN=quevu trial"))
}

// newest returns the folder with the highest version in dir.
func newest(dir string) (string, error) {
	all, err := os.ReadDir(dir)
	if err != nil {
		return "", err
	}
	numbers := func(s string) (n []int) {
		for _, p := range strings.FieldsFunc(s, func(r rune) bool { return r < '0' || r > '9' }) {
			i, _ := strconv.Atoi(p)
			n = append(n, i)
		}
		return n
	}
	sort.Slice(all, func(i, j int) bool {
		a, b := numbers(all[i].Name()), numbers(all[j].Name())
		for k := 0; k < len(a) && k < len(b); k++ {
			if a[k] != b[k] {
				return a[k] < b[k]
			}
		}
		return len(a) < len(b)
	})
	if len(all) == 0 {
		return "", fmt.Errorf("%s is empty", dir)
	}
	return filepath.Join(dir, all[len(all)-1].Name()), nil
}

func exe(name string) string {
	if runtime.GOOS == "windows" {
		return name + ".exe"
	}
	return name
}

func run(cmd *exec.Cmd) error {
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("%s: %w\n%s", filepath.Base(cmd.Path), err, out)
	}
	return nil
}
