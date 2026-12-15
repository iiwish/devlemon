#!/usr/bin/env bash
# Read-only checks; no user scans, approval prompts or publishing.
set -euo pipefail
cd "$(dirname "$0")/.."

version=$(awk -F'"' '/^var Version = / {print $2}' internal/version/version.go)
[[ "$version" =~ ^v[0-9]+\.[0-9]+\.[0-9]+$ ]] || { echo 'Expected stable source version' >&2; exit 1; }
if [[ "${GITHUB_REF_TYPE:-}" == tag && "$version" != "${GITHUB_REF_NAME:-}" ]]; then
    echo "Tag does not match $version" >&2
    exit 1
fi
for readme in README.md README_zh.md; do
    grep -F "source-$version-" "$readme" >/dev/null
done
grep -F "DEVLEMON_BUILD_VERSION:-${version#v}}" mac/scripts/build_app.sh >/dev/null
test -s "docs/releases/$version.md"
test -s skills/devlemon/SKILL.md
test -s skills/devlemon/agents/openai.yaml
grep -Fx 'name: devlemon' skills/devlemon/SKILL.md >/dev/null
for cmd in plan receipt; do
    ./devlemon help | grep -E "^  $cmd " >/dev/null
done
[[ "$(./devlemon version)" == "devlemon $version "* ]]
./devlemon rules check internal/rules/builtin/*.yaml
if [[ "${1:-}" == --app ]]; then
    app=build/DevLemon.app
    codesign --verify --deep --strict "$app"
    for key in CFBundleShortVersionString CFBundleVersion; do
        [[ "$(/usr/libexec/PlistBuddy -c "Print :$key" "$app/Contents/Info.plist")" == "${version#v}" ]]
    done
    [[ "$("$app/Contents/Helpers/devlemon" version)" == "devlemon $version "* ]]
    test -x "$app/Contents/Frameworks/Sparkle.framework/Sparkle"
    otool -l "$app/Contents/MacOS/DevLemon" | grep -F 'path @loader_path/../Frameworks (' >/dev/null
fi
echo "DevLemon $version: candidate checks passed."
