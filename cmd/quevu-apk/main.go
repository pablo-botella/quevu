// Command quevu-apk builds a program with a quevu window into an Android
// package, ready to install:
//
//	quevu-apk -id com.example.shop -name Shop -o shop.apk ./cmd/shop
//
// It needs the Android SDK with a platform, the build tools and the NDK
// (-sdk, or ANDROID_HOME) and a Java (JAVA_HOME). It needs no Gradle and
// no Android Studio. Without -key the package is signed with a key for
// trials, made the first time, that is good for nothing but that.
//
// A Go package of the program that brings classes of its own keeps them,
// compiled, in a file called quevu_android.dex: they go in too.
//
// Android does not let the pages of a web tab be of http, only of https,
// unless the package says so: -http says it, for a program that opens the
// page of a machine of its network, for instance.
//
// With -test it packages the tests of a Go package instead of a program.
// They run when the application is opened, and what they say is in the log
// of the system, under the name quevu:
//
//	quevu-apk -test -args "-test.v" -o tests.apk ./mypackage
//	adb install -r tests.apk
//	adb shell am start -n com.example.quevu/com.quevu.Screen
//	adb logcat -s quevu
package main

import (
	"archive/zip"
	"errors"
	"flag"
	"fmt"
	"html"
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
)

const minSDK = 26

var abis = map[string][2]string{
	"arm64": {"arm64-v8a", "aarch64-linux-android"},
	"amd64": {"x86_64", "x86_64-linux-android"},
}

type options struct {
	id, name   string
	version    int
	out, arch  string
	sdk, key   string
	background string
	args       string
	test, http bool
	pkg        string
}

func main() {
	var o options
	flag.StringVar(&o.id, "id", "com.example.quevu", "identifier of the application")
	flag.StringVar(&o.name, "name", "quevu", "name under its icon")
	flag.IntVar(&o.version, "version", 1, "number of the version; each update needs a greater one")
	flag.StringVar(&o.out, "o", "app.apk", "file to write")
	flag.StringVar(&o.arch, "arch", "arm64", "processors, with commas: arm64, amd64 (the emulator)")
	flag.StringVar(&o.sdk, "sdk", os.Getenv("ANDROID_HOME"), "folder of the Android SDK")
	flag.StringVar(&o.background, "background", "", "lets the program run without a screen, if the user agrees (package qandroid); says what for")
	flag.StringVar(&o.key, "key", "", "keystore to sign with; its password is read from QUEVU_APK_PASS")
	flag.StringVar(&o.args, "args", "", "arguments the program gets, separated by spaces")
	flag.BoolVar(&o.http, "http", false, "lets the pages of a web tab be of http, and not only of https")
	flag.BoolVar(&o.test, "test", false, "package the tests of a Go package, not a program")
	flag.Parse()
	if flag.NArg() != 1 || o.sdk == "" {
		flag.Usage()
		os.Exit(2)
	}
	o.pkg = flag.Arg(0)
	if err := build(o); err != nil {
		fmt.Fprintln(os.Stderr, "quevu-apk:", err)
		os.Exit(1)
	}
}

func build(o options) error {
	tools, err := newest(filepath.Join(o.sdk, "build-tools"))
	if err != nil {
		return err
	}
	platform, err := newest(filepath.Join(o.sdk, "platforms"))
	if err != nil {
		return err
	}
	ndk, err := newest(filepath.Join(o.sdk, "ndk"))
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
	files := map[string]string{} // by the name they have in the package
	var classes []string
	var program string
	for _, a := range strings.Split(o.arch, ",") {
		abi, ok := abis[a]
		if !ok {
			return fmt.Errorf("no such processor: %q", a)
		}
		so := filepath.Join(tmp, a, "libquevu.so")
		env := append(os.Environ(), "CGO_ENABLED=1", "GOOS=android", "GOARCH="+a,
			fmt.Sprintf("CC=%s --target=%s%d", clang, abi[1], minSDK))
		verb := []string{"build"}
		if o.test {
			verb = []string{"test", "-c"}
		}
		cmd := exec.Command("go", append(verb, "-buildmode=c-shared", "-trimpath",
			"-ldflags", "-s -w -extldflags=-Wl,-soname,libquevu.so,-z,max-page-size=16384", "-o", so, o.pkg)...)
		cmd.Env = env
		if err := run(cmd); err != nil {
			return err
		}
		files["lib/"+abi[0]+"/libquevu.so"] = so
		if classes == nil {
			if classes, program, err = classesOf(o, env); err != nil {
				return err
			}
		}
	}
	for i, dex := range classes {
		name := "classes.dex"
		if i > 0 {
			name = fmt.Sprintf("classes%d.dex", i+1)
		}
		files[name] = dex
	}

	manifest := filepath.Join(tmp, "AndroidManifest.xml")
	if err := os.WriteFile(manifest, []byte(manifestOf(o, program)), 0o600); err != nil {
		return err
	}
	base := filepath.Join(tmp, "base.apk")
	if err := run(exec.Command(filepath.Join(tools, exe("aapt2")), "link", "-o", base, "--manifest", manifest,
		"-I", filepath.Join(platform, "android.jar"), "--min-sdk-version", strconv.Itoa(minSDK),
		"--target-sdk-version", "36", "--version-code", strconv.Itoa(o.version), "--version-name", strconv.Itoa(o.version))); err != nil {
		return err
	}
	full := filepath.Join(tmp, "full.apk")
	if err := pack(base, full, files); err != nil {
		return err
	}
	if err := run(exec.Command(filepath.Join(tools, exe("zipalign")), "-f", "-P", "16", "4", full, o.out)); err != nil {
		return err
	}

	// Signing.
	java := filepath.Join(os.Getenv("JAVA_HOME"), "bin", exe("java"))
	if os.Getenv("JAVA_HOME") == "" {
		java = "java"
	}
	pass, key := os.Getenv("QUEVU_APK_PASS"), o.key
	if key == "" {
		if key, err = trialKey(java); err != nil {
			return err
		}
		pass = "android"
	}
	sign := exec.Command(java, "-jar", filepath.Join(tools, "lib", "apksigner.jar"), "sign", "--v4-signing-enabled", "false",
		"--ks", key, "--ks-pass", "env:QUEVU_APK_PASS", o.out)
	sign.Env = append(os.Environ(), "QUEVU_APK_PASS="+pass)
	return run(sign)
}

// classesOf finds the compiled Java of every package of the program, the
// one of the window among them, and the name of the program.
func classesOf(o options, env []string) (dex []string, program string, err error) {
	args := []string{"list", "-deps", "-f", "{{.Dir}}\t{{.ImportPath}}"}
	if o.test {
		args = append(args, "-test")
	}
	cmd := exec.Command("go", append(args, o.pkg)...)
	cmd.Env = env
	cmd.Stderr = os.Stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, "", fmt.Errorf("go list: %w", err)
	}
	seen := map[string]bool{}
	for _, l := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		dir, name, _ := strings.Cut(strings.TrimSpace(l), "\t")
		program = path.Base(strings.Fields(name)[0]) // the last one is what was asked for
		file := filepath.Join(dir, "quevu_android.dex")
		if seen[file] {
			continue
		}
		seen[file] = true
		if _, err := os.Stat(file); err == nil {
			dex = append(dex, file)
		}
	}
	if dex == nil {
		return nil, "", errors.New("the program does not use package qui of quevu, or uses one older than Android in it")
	}
	return dex, program, nil
}

// manifestOf writes the manifest. What runs without a screen, or what goes
// over http, is in it only when asked for: a package that does not need it
// does not say it may. Tests always may go over http, for the servers they
// start.
func manifestOf(o options, program string) string {
	permissions, service, cleartext := "", "", ""
	if o.test || o.http {
		cleartext = `
      android:usesCleartextTraffic="true"`
	}
	if o.background != "" {
		permissions = `
  <uses-permission android:name="android.permission.FOREGROUND_SERVICE"/>
  <uses-permission android:name="android.permission.FOREGROUND_SERVICE_SPECIAL_USE"/>
  <uses-permission android:name="android.permission.POST_NOTIFICATIONS"/>
  <uses-permission android:name="android.permission.WAKE_LOCK"/>`
		service = fmt.Sprintf(`
    <service android:name="com.quevu.Background" android:exported="false" android:foregroundServiceType="specialUse">
      <property android:name="android.app.PROPERTY_SPECIAL_USE_FGS_SUBTYPE" android:value="%s"/>
    </service>`, html.EscapeString(o.background))
	}
	return fmt.Sprintf(`<?xml version="1.0" encoding="utf-8"?>
<manifest xmlns:android="http://schemas.android.com/apk/res/android" package="%s">
  <uses-permission android:name="android.permission.INTERNET"/>%s
  <application android:label="%s" android:allowBackup="false" android:hasCode="true"
      android:enableOnBackInvokedCallback="true"%s>
    <meta-data android:name="quevu.args" android:value="%s"/>
    <activity android:name="com.quevu.Screen" android:exported="true" android:launchMode="singleTask"
        android:configChanges="orientation|screenSize|smallestScreenSize|screenLayout|keyboard|keyboardHidden|navigation"
        android:windowSoftInputMode="stateUnspecified|adjustResize">
      <intent-filter>
        <action android:name="android.intent.action.MAIN"/>
        <category android:name="android.intent.category.LAUNCHER"/>
      </intent-filter>
    </activity>%s
  </application>
</manifest>
`, html.EscapeString(o.id), permissions, html.EscapeString(o.name), cleartext,
		html.EscapeString(strings.TrimSpace(program+" "+o.args)), service)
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
	for name, file := range files {
		in, err := os.Open(file)
		if err != nil {
			return err
		}
		method := zip.Store
		if strings.HasSuffix(name, ".dex") {
			method = zip.Deflate
		}
		e, err := w.CreateHeader(&zip.FileHeader{Name: name, Method: method})
		if err == nil {
			_, err = io.Copy(e, in)
		}
		in.Close()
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
