# Creative Commons picture evaluation corpus

Seven photographs and five published illustrations test picture import, background selection and 16 by 16 conversion. These are third-party source images, not generated pixel art.

The PNGs are resized evaluation copies. OpenMoji originals are retained as SVG. Each image and its derivatives retain the license below. These licenses apply to the images, not to application code. Further crops, masks and pixel conversions must retain attribution and the applicable image license.

| Sample PNG | Creator | Source | Licence |
| :-- | :-- | :-- | :-- |
| [apple-white](apple-white.png) | Karl Thomas Moore | [Apple With White Background](https://commons.wikimedia.org/wiki/File:Apple_With_White_Background.jpg) | [CC BY-SA 4.0](https://creativecommons.org/licenses/by-sa/4.0/) |
| [red-apple](red-apple.png) | Abhijit Tembhekar | [Red Apple](https://commons.wikimedia.org/wiki/File:Red_Apple.jpg) | [CC BY 2.0](https://creativecommons.org/licenses/by/2.0/) |
| [fox-snow](fox-snow.png) | peggycadigan | [Vulpes Vulpes in snow](https://commons.wikimedia.org/wiki/File:Vulpes_Vulpes_in_snow.jpg) | [CC BY 2.0](https://creativecommons.org/licenses/by/2.0/) |
| [robin](robin.png) | Charles J. Sharp | [European robin](https://commons.wikimedia.org/wiki/File:European_robin_(Erithacus_rubecula).jpg) | [CC BY-SA 4.0](https://creativecommons.org/licenses/by-sa/4.0/) |
| [butterfly](butterfly.png) | Charles J. Sharp | [Peacock butterfly](https://commons.wikimedia.org/wiki/File:Peacock_butterfly_(Aglais_io)_2.jpg) | [CC BY-SA 3.0](https://creativecommons.org/licenses/by-sa/3.0/) |
| [cat-snow](cat-snow.png) | Von.grzanka | [Cat on snow](https://commons.wikimedia.org/wiki/File:Felis_catus-cat_on_snow.jpg) | [CC BY-SA 3.0](https://creativecommons.org/licenses/by-sa/3.0/) |
| [landscape](landscape.png) | Hannes Röst | [Fronalpstock](https://commons.wikimedia.org/wiki/File:Fronalpstock_big.jpg) | [CC BY-SA 3.0](https://creativecommons.org/licenses/by-sa/3.0/) |
| [fox-art](fox-art.png) | OpenMoji contributors | [OpenMoji 1F98A](https://github.com/hfg-gmuend/openmoji/blob/15.1.0/color/svg/1F98A.svg) | [CC BY-SA 4.0](https://creativecommons.org/licenses/by-sa/4.0/) |
| [rocket-art](rocket-art.png) | OpenMoji contributors | [OpenMoji 1F680](https://github.com/hfg-gmuend/openmoji/blob/15.1.0/color/svg/1F680.svg) | [CC BY-SA 4.0](https://creativecommons.org/licenses/by-sa/4.0/) |
| [flower-art](flower-art.png) | OpenMoji contributors | [OpenMoji 1F33B](https://github.com/hfg-gmuend/openmoji/blob/15.1.0/color/svg/1F33B.svg) | [CC BY-SA 4.0](https://creativecommons.org/licenses/by-sa/4.0/) |
| [octopus-art](octopus-art.png) | OpenMoji contributors | [OpenMoji 1F419](https://github.com/hfg-gmuend/openmoji/blob/15.1.0/color/svg/1F419.svg) | [CC BY-SA 4.0](https://creativecommons.org/licenses/by-sa/4.0/) |
| [boat-art](boat-art.png) | OpenMoji contributors | [OpenMoji 26F5](https://github.com/hfg-gmuend/openmoji/blob/15.1.0/color/svg/26F5.svg) | [CC BY-SA 4.0](https://creativecommons.org/licenses/by-sa/4.0/) |

The [manifest](manifest.json) records source URLs, modifications and SHA-256 hashes. Photographs came from Wikimedia thumbnails and were resized to a maximum 640-pixel long side, converted to PNG and stripped of embedded metadata. OpenMoji version 15.1.0 was rasterized at 640 by 640 pixels under its [published license](https://github.com/hfg-gmuend/openmoji/blob/15.1.0/LICENSE.txt).

## Testing by hand

Open Pixel Lab, choose From a picture, upload a PNG, select a crop or Whole picture, then Remove background or simplify. Check the enlarged and actual-size previews. The standalone investigation page also offers these examples and exports comparison results.

- Start with apple-white: compare zero tolerance with 4 and 8, undoing between trials. Fit the cutout and inspect its stem, highlight and reflection.
- Use red-apple for a smooth light backdrop and cast shadow. Look for retained shadow fragments or damaged edges.
- Use fox-snow and cat-snow for fur against a similar-colored backdrop. Compare a close crop with the whole picture. These are deliberate difficult cases.
- Use robin and butterfly for background clutter and thin details. Try separate selections and erase/restore repairs.
- Keep landscape as a negative control: there is no obvious single subject to extract. Compare ordinary conversion with simplification.
- OpenMoji examples already have transparent backgrounds. Test fitting and palette choices without removing a background. Inspect fox eyes, the rocket window, flower stem, octopus limbs and boat mast.

## Offline tests

The tests use the checked-in images. Run `sh scripts/npm.sh run check` from the repository root after [installing the web dependencies](../../../docs/public/development.md). The photographs have no ground-truth masks. Retained pixel counts measure selection size, not segmentation accuracy.
