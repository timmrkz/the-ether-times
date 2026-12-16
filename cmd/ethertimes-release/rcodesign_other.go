//go:build !darwin

package main

// rcodesignHere is apple-codesign's build for Linux on x86-64, GitHub's
// own runners, see rcodesign.go.
var rcodesignHere = rcodesignBuild{"x86_64-unknown-linux-musl", "dbe85cedd8ee4217b64e9a0e4c2aef92ab8bcaaa41f20bde99781ff02e600002"}
