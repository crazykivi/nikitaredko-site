#!/usr/bin/env bash
set -euo pipefail
BASE="${1:-origin/main}"
PATHS=('*_test.go' '*.spec.*' '*.test.*' '*__tests__*')

# удалили/переименовали тестовый файл — плохо
if git diff --name-status "$BASE"...HEAD -- "${PATHS[@]}" | grep -Eq '^(D|R)'; then
  echo "[TEST-GUARD] reject: test file deleted/renamed"; exit 1
fi
# добавили skip — плохо
if git diff "$BASE"...HEAD -- "${PATHS[@]}" | grep '^+' | grep -Eq 't\.Skip|\.skip\(|xit\(|xdescribe\(|xtest\('; then
  echo "[TEST-GUARD] reject: skip marker added"; exit 1
fi

# ослабили ассерты — плохо: суммарное число проверок не должно уменьшаться.
# Раньше отклонялось любое удаление строки из тестов, что блокировало легитимное
# обновление тестов при изменении поведения (переименование кейсов, новые assert).
# Теперь считаем именно ассерты: их число на HEAD не должно быть меньше, чем на BASE.
count_asserts() {
  local ref="$1" n
  n=$(git grep -h -E 'expect\(|assert\.|require\(|t\.Error|t\.Fatal|toBe|toEqual|toThrow' "$ref" -- "${PATHS[@]}" 2>/dev/null | wc -l || true)
  echo "${n:-0}"
}
base_n=$(count_asserts "$BASE")
head_n=$(count_asserts HEAD)
if [ "$head_n" -lt "$base_n" ]; then
  echo "[TEST-GUARD] reject: assertion count decreased ($base_n -> $head_n)"; exit 1
fi
echo "[TEST-GUARD] pass"