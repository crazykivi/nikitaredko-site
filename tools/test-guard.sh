#!/usr/bin/env bash
set -euo pipefail
BASE="${1:-origin/main}"
PATHS=('*_test.go' '*.spec.*' '*.test.*' '*__tests__*')

# удалили/переименовали тестовый файл — плохо
if git diff --name-status "$BASE"...HEAD -- "${PATHS[@]}" | grep -Eq '^(D|R)'; then
  echo "[TEST-GUARD] reject: test file deleted/renamed"; exit 1
fi
# удалили строки из тестов — плохо (ослабили ассерты)
if git diff "$BASE"...HEAD -- "${PATHS[@]}" | grep '^-' | grep -v '^---' | grep -q .; then
  echo "[TEST-GUARD] reject: lines removed from tests"; exit 1
fi
# добавили skip — плохо
if git diff "$BASE"...HEAD -- "${PATHS[@]}" | grep '^+' | grep -Eq 't\.Skip|\.skip\(|xit\(|xdescribe\(|xtest\('; then
  echo "[TEST-GUARD] reject: skip marker added"; exit 1
fi
echo "[TEST-GUARD] pass"