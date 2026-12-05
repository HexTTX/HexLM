# HexLM 代码签名工具

`hexlm-codesign` 给软件线生成代码签名密钥，并给每个要推升级的版本签升级清单。终端检查升级时用后台登记的公钥核验清单签名，下载安装包时核对大小与 SHA-256，核验不过的升级不该装。

私钥只在会长自己的电脑上。后台只收公钥、清单和签名，从不经手私钥。

## 拿到工具

工具随服务端发布包提供，在解压后的目录里（Windows 上是 `hexlm-codesign.exe`）。从源码构建：

```bash
go build -o hexlm-codesign ./cmd/hexlm-codesign
```

## 一次性：生成并登记密钥

```bash
hexlm-codesign keygen -out codesign.key
```

- 在当前目录写出私钥文件 `codesign.key`（文件权限 0600），并打印公钥与指纹。
- 目标文件已存在时拒绝覆盖：丢了旧私钥，用它签过的版本就再也推不了升级。
- 把打印的公钥粘贴到后台「版本管理」里代码签名卡，点击「登记公钥」打开「登记代码签名公钥」弹窗提交。没登记之前发布的版本收不到升级推送。

私钥丢了或要换时，用 `pubkey` 先确认手上的是哪一把：

```bash
hexlm-codesign pubkey -key codesign.key
```

它从私钥算出公钥与指纹，和后台显示的指纹对一下。换钥在同一张卡上点「更换公钥」（弹窗标题为「更换代码签名公钥」），要输入现用公钥指纹的前 8 位确认。换钥之前发布的版本不能再推，要用新钥发新版本。

## 每个版本：签清单并交给后台

1. 在后台「版本管理」发布版本，把安装包传到自己的下载地址。
2. 在版本行点「交清单」，复制对话框里的签名命令，补上下载直链与安装包：

   ```bash
   hexlm-codesign sign -software <软件线 ID> -version <版本 ID> -number 1.2.0 -code 120 \
     -platform windows -url https://example.com/setup-1.2.0.exe -package setup-1.2.0.exe
   ```

   - `-software`、`-version`、`-number`、`-code`、`-platform` 必须与这个版本在后台的记录一致，对不上的清单后台不收。复制来的命令已经填好。平台支持 `all`、`windows`、`macos`、`linux`、`android`、`ios`；`-platform all` 签出的跨平台通用清单可被各平台 SDK（`1.0.1+`）正常校验接收。
   - `-url` 是终端下载安装包的地址；`-package` 是本机的安装包文件，工具算它的大小与 SHA-256 写进清单。
   - `-min` 是这个安装包能覆盖安装的最低版本码，默认 0 表示不限。
   - `-key` 默认读当前目录的 `codesign.key`；`-out` 默认写出 `manifest.json` 与 `manifest.sig`。
3. 在同一个对话框里选上 `manifest.json` 与 `manifest.sig`。后台先验签，再核对软件线、版本、版本号、版本码与平台，确认后显示下载直链、大小、摘要与最低起装版本码，提交后这个版本就能推升级。

## 自己核验

交之前可以按终端的做法先核验一遍：

```bash
hexlm-codesign verify -pub <后台登记的公钥> -manifest manifest.json -sig manifest.sig -package setup-1.2.0.exe
```

先验签名，给了 `-package` 再核对安装包的大小与摘要。通过时打印 `verified` 与版本信息，不通过时退出码为 1。

## 保管私钥

- 私钥文件是一行 base64，谁拿到都能签出你的终端会安装的升级。不要放进代码仓库、共享盘或聊天记录。
- 留一份离线备份，比如加密的 U 盘。
- 怀疑泄露时立刻在后台换钥，并用新钥给新版本签清单。
