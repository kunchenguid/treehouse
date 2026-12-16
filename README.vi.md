<h1 align="center">treehouse</h1>

<p align="center">
  <a href="https://github.com/kunchenguid/treehouse/actions/workflows/ci.yml"><img alt="CI" src="https://img.shields.io/github/actions/workflow/status/kunchenguid/treehouse/ci.yml?style=flat-square&label=CI" /></a>
  <a href="https://github.com/kunchenguid/treehouse/actions/workflows/release.yml"><img alt="Release" src="https://img.shields.io/github/actions/workflow/status/kunchenguid/treehouse/release.yml?style=flat-square&label=Release" /></a>
  <a href="#"><img alt="Platform" src="https://img.shields.io/badge/platform-macOS%20%7C%20Linux%20%7C%20Windows-blue?style=flat-square" /></a>
  <a href="https://x.com/kunchenguid"><img alt="X" src="https://img.shields.io/badge/X-@kunchenguid-black?style=flat-square" /></a>
  <a href="https://discord.gg/Wsy2NpnZDu"><img alt="Discord" src="https://img.shields.io/discord/1439901831038763092?style=flat-square&label=discord" /></a>
</p>

<h3 align="center">Dùng worktree mà không phải tự quản lý.</h3>

<p align="center"><a href="README.md">English</a> · <a href="README.ar.md">العربية</a> · <a href="README.de.md">Deutsch</a> · <a href="README.es.md">Español</a> · <a href="README.fr.md">Français</a> · <a href="README.ja.md">日本語</a> · <a href="README.ko.md">한국어</a> · <a href="README.pt-BR.md">Português (Brasil)</a> · <a href="README.ru.md">Русский</a> · <strong>Tiếng Việt</strong> · <a href="README.zh-CN.md">简体中文</a> · <a href="README.zh-Hant.md">繁體中文</a></p>

<p align="center">
  <img src="https://raw.githubusercontent.com/kunchenguid/treehouse/main/demo.gif" alt="Bản minh họa Treehouse" width="800" />
</p>

Cấp cho mỗi tác tử một bản sao riêng của kho mã, sẵn sàng dùng ngay.

Nếu tạo worktree mới cho mỗi phiên của tác tử, bạn sẽ bắt đầu mà chưa có các gói phụ thuộc và bộ nhớ đệm bản dựng cũng trống.
Treehouse giữ một nhóm worktree và cấp lại khi cần, nên các tác tử có thể bắt đầu trong môi trường đã chuẩn bị sẵn mà không cản trở nhau.

## Cài đặt

```sh
curl -fsSL https://kunchenguid.github.io/treehouse/install.sh | sh
```

Windows: `irm https://kunchenguid.github.io/treehouse/install.ps1 | iex`. [Cài bằng Nix, Go hoặc từ mã nguồn](docs/install.md)

## Sử dụng

```sh
$ cd myproject
$ treehouse get -b my-task # vào worktree trên một nhánh mới
🌳 Entered worktree at ~/.treehouse/myproject-a1b2c3/1/myproject. Type 'exit' to return.

$ claude                       # chạy tác tử bất kỳ, sửa mã và đẩy nhánh của bạn

$ exit                         # trả lại worktree
🌳 Worktree returned to pool.
```

Hoặc gửi chỉ dẫn sau cho tác tử bạn đang dùng:

```text
Cài Treehouse từ https://github.com/kunchenguid/treehouse. Sau đó, cấp cho mỗi tác tử bạn khởi chạy trong kho mã này một worktree riêng bằng `treehouse get --lease` và trả lại worktree khi tác tử đó làm xong.
```

Với tập lệnh chỉ cần đường dẫn, không cần mở trình shell con:

```sh
path=$(treehouse get --lease)
treehouse return "$path"
```

## Bạn nhận được gì

- **Dùng được ngay**: các gói phụ thuộc và bộ nhớ đệm bản dựng từ lần trước vẫn còn.
- **Không xung đột**: worktree đang được sử dụng không được cấp cho ai khác.
- **Mang theo tệp cục bộ**: commit [`.worktreeinclude`](docs/reference.md#seeding-gitignored-files) để liệt kê các tệp bị Git bỏ qua, chẳng hạn như `.env`, cần sao chép vào worktree.
- **Không có tiến trình chạy nền**: không cần daemon, chỉ có lệnh. Git là mặc định, Jujutsu được hỗ trợ thử nghiệm.

## Treehouse sẽ không làm gì

- Cấp worktree còn công việc chưa commit hoặc chưa hợp nhất, hoặc thuộc về một bản sao khác của kho mã.
- Bỏ các thay đổi chưa commit trong tệp được theo dõi hoặc các tệp chưa được theo dõi và không bị bỏ qua mà không hỏi. Hãy commit và đẩy nhánh trước khi `exit`: worktree sẽ được đặt lại khi bạn trả. Lưu các chỉnh sửa đối với tệp được sao chép vào worktree ở nơi khác; Treehouse xóa những bản sao đó mà không hỏi.
- Xóa bất cứ thứ gì bằng `treehouse prune` nếu bạn chưa thêm `--yes`.

## Tài liệu

- [Tham chiếu](docs/reference.md): mọi lệnh, cờ và tùy chọn cấu hình
- [Khôi phục trạng thái nhóm worktree bị mất](docs/reference.md#recovering-missing-pool-state)
- [Chia sẻ theo cơ chế sao chép khi ghi trên APFS](docs/reference.md#apfs-copy-on-write-sharing)
- [Tệp cấu hình](treehouse.toml.example)
- [Cách hoạt động và lý do thiết kế](docs/design.md)

## Đóng góp

[CONTRIBUTING.md](CONTRIBUTING.md)

## Lịch sử sao

<a href="https://www.star-history.com/?repos=kunchenguid%2Ftreehouse&type=date&legend=top-left">
 <picture>
   <source media="(prefers-color-scheme: dark)" srcset="https://api.star-history.com/chart?repos=kunchenguid/treehouse&type=date&theme=dark&legend=top-left" />
   <source media="(prefers-color-scheme: light)" srcset="https://api.star-history.com/chart?repos=kunchenguid/treehouse&type=date&legend=top-left" />
   <img alt="Biểu đồ lịch sử sao" src="https://api.star-history.com/chart?repos=kunchenguid/treehouse&type=date&legend=top-left" />
 </picture>
</a>
