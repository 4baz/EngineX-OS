#!/bin/sh
# Builds and runs the ColorFX unit tests on a build host (nothing compiles on the Mac).
#   native aarch64:  sh run_tests.sh
#   armhf:           CC=arm-linux-gnueabihf-gcc EXTRA='-mthumb -march=armv7-a -mfpu=neon -mfloat-abi=hard' sh run_tests.sh
#   sanitizers:      EXTRA='-O1 -g -fsanitize=address,undefined' sh run_tests.sh      (TSan: -fsanitize=thread)
#   one test:        sh run_tests.sh test_cfx_prim
# -ffp-contract=off keeps float results identical between armhf and arm64 (no fused multiply-add on one only).
# The hygiene test links without -lm on purpose: the module must not need libm.
set -eu
cd "$(dirname "$0")"
CC=${CC:-gcc}
CFLAGS="-std=c99 -O2 -Wall -Wextra -Werror -pedantic -ffp-contract=off ${EXTRA:-}"
OUT=${OUT:-/tmp/cfx-tests-$$}
mkdir -p "$OUT"
if [ $# -gt 0 ]; then tests="$*"; else tests=$(ls test_cfx_*.c | sed 's/\.c$//'); fi
fail=0
for t in $tests; do
    libs="-lm"
    [ "$t" = test_cfx_hygiene ] && libs=""
    # shellcheck disable=SC2086
    if ! $CC $CFLAGS "$t.c" $libs -o "$OUT/$t"; then echo "BUILD FAIL $t"; fail=1; continue; fi
    if ! "$OUT/$t"; then echo "RUN FAIL $t"; fail=1; fi
done
rm -rf "$OUT"
[ $fail -eq 0 ] && echo "ALL PASS" || echo "SOME FAILED"
exit $fail
