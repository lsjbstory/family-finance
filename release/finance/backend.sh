#!/bin/sh
set -eu
CGO_ENABLED=0 go build -buildvcs=false -trimpath -tags timetzdata -ldflags "-s -w -X main.Version=1.0 -X main.CommitHash=release -X github.com/mayswind/ezbookkeeping/pkg/settings.FamilyFinanceVersion=1.0" -o "$1" ezbookkeeping.go
