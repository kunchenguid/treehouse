<h1 align="center">treehouse</h1>

<p align="center">
  <a href="https://github.com/kunchenguid/treehouse/actions/workflows/ci.yml"><img alt="CI" src="https://img.shields.io/github/actions/workflow/status/kunchenguid/treehouse/ci.yml?style=flat-square&label=CI" /></a>
  <a href="https://github.com/kunchenguid/treehouse/actions/workflows/release.yml"><img alt="Release" src="https://img.shields.io/github/actions/workflow/status/kunchenguid/treehouse/release.yml?style=flat-square&label=Release" /></a>
  <a href="#"><img alt="Platform" src="https://img.shields.io/badge/platform-macOS%20%7C%20Linux%20%7C%20Windows-blue?style=flat-square" /></a>
  <a href="https://x.com/kunchenguid"><img alt="X" src="https://img.shields.io/badge/X-@kunchenguid-black?style=flat-square" /></a>
  <a href="https://discord.gg/Wsy2NpnZDu"><img alt="Discord" src="https://img.shields.io/discord/1439901831038763092?style=flat-square&label=discord" /></a>
</p>

<h3 align="center">استخدم أشجار العمل دون عناء إدارتها.</h3>

<p align="center"><a href="README.md">English</a> · <strong>العربية</strong> · <a href="README.de.md">Deutsch</a> · <a href="README.es.md">Español</a> · <a href="README.fr.md">Français</a> · <a href="README.ja.md">日本語</a> · <a href="README.ko.md">한국어</a> · <a href="README.pt-BR.md">Português (Brasil)</a> · <a href="README.ru.md">Русский</a> · <a href="README.vi.md">Tiếng Việt</a> · <a href="README.zh-CN.md">简体中文</a> · <a href="README.zh-Hant.md">繁體中文</a></p>

<p align="center">
  <img src="https://raw.githubusercontent.com/kunchenguid/treehouse/main/demo.gif" alt="عرض توضيحي لـ Treehouse" width="800" />
</p>

امنح كل وكيل نسخة مستقلة من المستودع، جاهزة للاستخدام فورًا.

عند إنشاء شجرة عمل جديدة لكل جلسة، لا تكون التبعيات مثبّتة وتكون ذاكرة البناء المؤقتة فارغة.
يحتفظ Treehouse بمجموعة من أشجار العمل ويعيد توزيعها. هكذا يبدأ وكلاؤك في بيئة مُعدّة مسبقًا دون أن يتداخل عملهم.

## التثبيت

```sh
curl -fsSL https://kunchenguid.github.io/treehouse/install.sh | sh
```

ويندوز: `irm https://kunchenguid.github.io/treehouse/install.ps1 | iex`. [التثبيت عبر Nix أو Go أو من الشفرة المصدرية](docs/install.md)

## الاستخدام

```sh
$ cd myproject
$ treehouse get -b my-task # ادخل شجرة عمل على فرع جديد
🌳 Entered worktree at ~/.treehouse/myproject-a1b2c3/1/myproject. Type 'exit' to return.

$ claude                       # شغّل أي وكيل، وأجرِ التعديلات، وادفع فرعك

$ exit                         # أعد شجرة العمل إلى المجموعة
🌳 Worktree returned to pool.
```

أو أعطِ الوكيل الذي تستخدمه بالفعل التعليمات التالية:

```text
ثبّت Treehouse من https://github.com/kunchenguid/treehouse ثم خصّص لكل وكيل تشغّله في هذا المستودع شجرة عمل مستقلة بالأمر `treehouse get --lease`، وأعدها عند انتهاء الوكيل من عمله.
```

إذا احتاج برنامج نصي إلى مسار فقط دون فتح صدفة فرعية:

```sh
path=$(treehouse get --lease)
treehouse return "$path"
```

## المزايا

- **جاهزة فورًا**: تبقى التبعيات وذاكرة البناء المؤقتة من آخر استخدام.
- **لا تداخل**: لا تُخصّص شجرة عمل قيد الاستخدام لأي طرف آخر.
- **ملفاتك المحلية تنتقل معك**: ثبّت ملف [`.worktreeinclude`](docs/reference.md#seeding-gitignored-files) في المستودع لتحديد الملفات التي يتجاهلها Git، مثل `.env`، لنسخها إلى شجرة العمل.
- **لا شيء يعمل في الخلفية**: لا خدمة تعمل في الخلفية، بل أمر فقط. يدعم Git افتراضيًا وJujutsu تجريبيًا.

## ما لا يفعله Treehouse

- لا يخصّص شجرة عمل فيها تغييرات لم تُثبَّت بعد أو عمل لم يُدمج بعد، ولا شجرة تخصّ نسخة مستنسخة أخرى.
- لا يتخلّص من التغييرات غير المثبّتة في الملفات المتتبَّعة أو من الملفات غير المتتبَّعة التي لا يتجاهلها Git دون أن يسألك. ثبّت تغييراتك وادفعها قبل `exit`، لأن شجرة العمل تُعاد إلى حالتها الأصلية عند إرجاعها. احفظ تعديلاتك على الملفات المنسوخة إلى شجرة العمل في مكان آخر؛ يزيل Treehouse تلك النسخ دون أن يسألك.
- لا يحذف `treehouse prune` أي شيء ما لم تُضِف `--yes`.

## التوثيق

- [المرجع](docs/reference.md): جميع الأوامر والخيارات والإعدادات
- [استعادة حالة المجموعة المفقودة](docs/reference.md#recovering-missing-pool-state)
- [المشاركة بالنسخ عند الكتابة على APFS](docs/reference.md#apfs-copy-on-write-sharing)
- [ملف الإعدادات](treehouse.toml.example)
- [كيف يعمل ولماذا صُمّم هكذا](docs/design.md)

## المساهمة

[CONTRIBUTING.md](CONTRIBUTING.md)

## سجل النجوم

<a href="https://www.star-history.com/?repos=kunchenguid%2Ftreehouse&type=date&legend=top-left">
 <picture>
   <source media="(prefers-color-scheme: dark)" srcset="https://api.star-history.com/chart?repos=kunchenguid/treehouse&type=date&theme=dark&legend=top-left" />
   <source media="(prefers-color-scheme: light)" srcset="https://api.star-history.com/chart?repos=kunchenguid/treehouse&type=date&legend=top-left" />
   <img alt="مخطط سجل النجوم" src="https://api.star-history.com/chart?repos=kunchenguid/treehouse&type=date&legend=top-left" />
 </picture>
</a>
