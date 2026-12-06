#!/bin/sh
set -e
# 密钥目录/文件只允许属主访问：新生成的私钥与派生 secret 不能对同机其他进程可读
umask 077
KEY_DIR=/run/rpicx
tighten() {
  if ! chmod "$1" "$2" 2>/dev/null; then
    echo "rpicx: cannot chmod $1 $2; if this volume was created by an older root image, run: chown -R 10001:10001 <rpicxkeys volume>" >&2
    exit 1
  fi
}
mkdir -p "$KEY_DIR"
tighten 700 "$KEY_DIR"
if [ ! -f "$KEY_DIR/jwt_private.pem" ]; then
  openssl genrsa -out "$KEY_DIR/jwt_private.pem" 2048 >/dev/null 2>&1
  openssl rsa -in "$KEY_DIR/jwt_private.pem" -pubout -out "$KEY_DIR/jwt_public.pem" >/dev/null 2>&1
fi
# 收紧历史遗留文件的权限（卷从旧版本升级时可能仍为 0644）
tighten 600 "$KEY_DIR/jwt_private.pem"
for key_file in "$KEY_DIR"/*.key; do
  if [ -f "$key_file" ]; then tighten 600 "$key_file"; fi
done
load_or_create_key() {
  name="$1"; file="$KEY_DIR/$1.key"
  if [ -n "$(eval echo \${$name:-})" ]; then return; fi
  if [ -f "$file" ]; then eval "export $name=$(cat "$file")"; return; fi
  value="$(head -c 32 /dev/urandom | base64)"
  printf '%s' "$value" > "$file"
  eval "export $name=$value"
}
load_or_create_key CONFIG_ENCRYPTION_KEY
load_or_create_key MFA_ENCRYPTION_KEY
load_or_create_key AUTH_CSRF_SECRET
load_or_create_key SHARE_SIGNING_SECRET
export JWT_PRIVATE_KEY_FILE="$KEY_DIR/jwt_private.pem"
export JWT_PUBLIC_KEY_FILE="$KEY_DIR/jwt_public.pem"
cmd="$1"
shift || true
exec "/app/$cmd" "$@"
