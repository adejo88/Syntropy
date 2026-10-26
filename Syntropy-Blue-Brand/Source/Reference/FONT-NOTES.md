# Font identification, files and provenance

## Supplied custom fonts

**SyntropyWordmark Regular** is a limited-character OpenType/CFF font with
4000 units per em. Supported characters: space, S, n, o, p, r, t, y. It includes
the approved modified y as an alternate glyph. `calt` substitutes that glyph
after p; `ss01` explicitly selects it. Seven kerning pairs reconstruct the name.

**SyntropyDescriptor Regular** is a limited-character OpenType/CFF font with
1000 units per em. Supported characters: space, &, F, H, I, O, P, S, T, W. Twelve
kerning pairs and the editable master's positions reproduce the descriptor.

Each is supplied as an installable OTF and an embedded/web WOFF2. Both fonts
use genuine glyph outlines, Unicode cmaps, horizontal metrics, names and OpenType
layout tables. These are purpose-built identity fonts, not complete alphabets or
confirmed copies of an original commercial typeface. Unsupported characters
display the missing-glyph box.

## Existing-font comparison

The wordmark was compared against rendered specimens of Figtree 700/800/900,
Nunito Sans 700/800/900, Montserrat 700/800/900, and Poppins SemiBold/Bold/ExtraBold/
Black. Under a uniform S-height match, the smallest mean glyph-width difference
was 11.869 SVG units for Nunito Sans 700. Letter construction and the modified
final y also differed. No tested candidate was an exact match; this is a bounded
comparison, not proof that the original typeface does not exist.

The descriptor was compared against Quicksand, Comfortaa, Nunito Sans and
Figtree at 400/500/600. Width metrics and actual rendered specimens are in
Validation/. The smallest mean width difference among tested candidates was
1.999 SVG units for Nunito Sans 600. Rounded terminal construction and spacing
were still different, so the faithful custom descriptor font was used.

Candidate fonts came from the official Google Fonts repository:

- [Poppins files](https://github.com/google/fonts/tree/main/ofl/poppins)
- [Montserrat files](https://github.com/google/fonts/tree/main/ofl/montserrat)
- [Figtree files](https://github.com/google/fonts/tree/main/ofl/figtree)
- [Nunito Sans files](https://github.com/google/fonts/tree/main/ofl/nunitosans)
- [Quicksand files](https://github.com/google/fonts/tree/main/ofl/quicksand)
- [Comfortaa files](https://github.com/google/fonts/tree/main/ofl/comfortaa)

Their accompanying OFL files were read and retained under
Validation/Font-Research-Licenses/. Candidate font binaries are not redistributed
in this package, and their outlines were not copied into the custom font files.

## Permissions and underlying artwork

The two custom font files were generated from the artwork supplied for this
task, with original curve cleanup and font engineering. Their use with this
identity is the purpose of the supplied files. No commercial substitute-font
binary is included, and no third-party candidate font licence is assigned to
these custom fonts. Rights in the underlying brand artwork are unchanged; this
package does not establish ownership of that artwork or grant a new public
licence to the identity.

Brand-sheet supporting headings and body copy use DejaVu Sans Bold and Regular
as directed in the supplied guidelines. Those supporting text objects are
outlined in the portable sheet. DejaVu font binaries are not included in the
package. Their source and licensing information are maintained at
[the DejaVu Fonts project](https://dejavu-fonts.github.io/).
