#!/bin/sh
set -eu
export NODE_ENV=production VITE_FAMILY_FINANCE=1
node node_modules/vue-tsc/bin/vue-tsc.js --noEmit
node node_modules/vite/bin/vite.js build --outDir "$1"
cp "$1/family.html" "$1/index.html"
node -e 'const fs=require("node:fs"),f=process.argv[1],m=JSON.parse(fs.readFileSync(f));Object.assign(m,{name:"Family Finance",short_name:"Family Finance",description:"家庭财务管理",lang:"zh-CN"});fs.writeFileSync(f,JSON.stringify(m))' "$1/manifest.json"
for page in family mobile desktop; do cp "$1/index.html" "$1/$page.html"; done
