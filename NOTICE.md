# Credits and third-party notices

## Copyright

**whale-musume original code and documentation**:
Copyright © 2026 AndydevCn and whale-musume contributors.

This standalone project is licensed under the **GNU Affero General Public
License, version 3.0 (AGPL-3.0)**. The full license text is in
[`LICENSE`](LICENSE).

`whale-musume` is a standalone Go desktop pet derived from the DSH plugin
[`dsh-whale-musume`](https://github.com/Sutera-Diffusus/dsh-whale-musume)
by **Sutera-Diffusus** (MIT License, Copyright © 2026 Sutera-Diffusus).

The upstream project was inspected at commit
`64e141df933ece74abfbde1e567a45985844d807` (installed package version 2.5.4).

## Reused from upstream

- **Artwork**: 17 selected 512×512 transparent WebP character images from
  `assets/` (idle-cute, react-head, react-belly, react-tail, blush, pick-up,
  star, daily-coffee, daily-stretch, tail-swing, wink, running, thinking,
  success, celebrate, eat, angry). They are embedded in the source tree and
  compiled into the executable with `go:embed`.
- **Motion/animation language** and numeric keyframe tables were translated
  from the upstream JavaScript/CSS implementation into Go.
- **Interaction dialogue**: 30 lines were taken from
  `DIALOGUE.interact.{feed,poke,praise}` in `assets/whale-moe-core.js`.
  Trailing emoji were removed because the Go/GDI text rasterizer does not
  render color emoji.
- The visual styling of the speech bubble (rounded white card, small tail,
  soft shadow, pop/fade timing) follows the upstream CSS.

## License files

- **Project license**: [`LICENSE`](LICENSE) contains the official GNU Affero
  General Public License v3.0 text. Original whale-musume code and docs are
  distributed under AGPL-3.0; see the "Copyright" section above.
- **Upstream MIT license**: the full upstream MIT text is reproduced in
  [`prototype/LICENSE-dsh-whale-musume.txt`](prototype/LICENSE-dsh-whale-musume.txt).
  The 17 drawings, upstream dialogue lines and the parts inspired by upstream
  code remain available under MIT with their copyright notice intact. MIT is
  compatible with distribution of the combined work under AGPL-3.0; the
  upstream notice is not removed or replaced.
- Third-party Go modules:
  - `golang.org/x/image` v0.49.0 (BSD-3-Clause)
  - `golang.org/x/sys` v0.51.0 (BSD-3-Clause)

## Not affiliated

This is a community-made standalone desktop program. It is not an official
DeepSeek product and is not endorsed by DeepSeek or by the upstream author.
“DeepSeek Harness” is named only to describe where this pet was originally
extracted from.
