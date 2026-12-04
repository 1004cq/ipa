# 部署指南

## 1. 服务器要求

- Ubuntu 22.04+ / Debian 12+
- 已安装 zsign
- 域名 + HTTPS

## 2. 安装 zsign

```bash
sudo apt update
sudo apt install -y git g++ pkg-config libssl-dev unzip
git clone https://github.com/zhlynn/zsign.git
cd zsign/build/linux
make clean && make
sudo cp zsign /usr/local/bin/
```

## 3. 部署服务

```bash
# 创建目录
sudo mkdir -p /opt/ipa/{certs,uploads,signed,plists,udids,logs}
sudo chown -R $USER:$USER /opt/ipa

# 上传你的 p12 和 mobileprovision 到 /opt/ipa/certs/

# 编译
make build

# 使用 systemd（参考 deploy/ipa.service）
```

## 4. Nginx 示例

参考 `deploy/nginx.conf`。

## 5. Docker

```bash
docker build -t ipa-signer .
docker run -d \
  -v /opt/ipa:/opt/ipa \
  -e P12_PASSWORD=yourpassword \
  -p 8080:8080 \
  ipa-signer
```
