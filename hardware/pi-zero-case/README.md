# Foothold · Pi Zero case

Print a snap-fit case for a **headerless Raspberry Pi Zero W or Zero 2 W**. The tray holds the board and grips the power cable. A straight micro-USB plug fits inside, leaving only the cord outside. The assembled case measures 92 × 82 × 22 mm.

**[Three-color case · Bambu Studio 3MF](v3/Foothold-Trio-A1-mini-0.4.3mf)**

Print the black tray and lid together on one A1 mini plate. White silk and lime form the signal mark, wordmark and underside symbols. Bambu Studio estimates **2 h 38 min · 59.7 g · four filament changes** including the prime tower and purge.

| Single-color STL | What prints |
| --- | --- |
| [Embossed case](v3/Foothold-Embossed.stl) | Both halves, with the Foothold wordmark and icon on the lid, opening arrows and power mark underneath |
| [Plain top](v3/Foothold-Plain-Top.stl) | Vented lid with no lettering or recesses for artwork |
| [Plain bottom](v3/Foothold-Plain-Bottom.stl) | Tray with board clips, cable grip and no markings |

All four downloads use the same fit. The lid can slide a nominal **0.34 mm total on each axis** across the tray. The earlier silk green pair allowed 0.64 mm per axis. Let both halves cool, then check the fit before installing the Pi.

## Print the case

1. Open the 3MF **as a project** in Bambu Studio. Select **A1 mini**, **0.4 mm nozzle** and **Smooth PEI / High Temp Plate** for a smooth holographic sheet. Check the surface again in the print dialog.
2. Keep both outside faces on the bed, clips up. The shells occupy 170 × 92 mm with a 6 mm gap. Leave the prime tower behind them.
3. Map the project colors to the loaded AMS lite slots. Slice locally and check the first layer. The white and lime details are flush with the shell and occupy the first two layers.

| Project filament | PLA | Detail |
| --- | --- | --- |
| 1 | Black | Both shells, posts, clips and cable grip |
| 2 | White silk | Lettering, inner signal stroke, bolt, rails and inner arrows |
| 3 | Lime matte | Outer signal stroke, dot and outer arrows |

**For the STLs**, import in millimeters at 100% scale and keep the supplied orientation. Use 0.20 mm layers, four walls, 20% gyroid infill and supports off with a 0.4 mm nozzle. The embossed file holds two separate shells in one layout. The marks rise 0.40 mm above shallow panels. Their tops touch the bed so the surrounding faces lie flat. The plain parts have uninterrupted surfaces around the vents.

The [top view](silk/views/top.jpg) shows the earlier green finish, 64 mm wordmark and 45 lid vents. The artwork comes from [the Foothold banner](../../docs/foothold.svg).

## Check the cable first

Choose a **straight micro-USB power plug**. With the plug seated, allow up to **14 mm wide × 10 mm thick × 30 mm long** for the molded body and boot. Measure length from the edge of the PCB to the start of the round, flexible jacket. Flat, right-angle and long rigid boots may interfere.

The target jacket diameter is **2.4–4.4 mm**. Two flexible leaves rise from the tray and grip the cord from the sides. The lid closes over a split 5.2 mm inner opening and a flared outer exit. A plug wider than the inner opening stays captive even if it comes unplugged. The grip is for ordinary handling. A hard tug can still pull the plug out of the Pi, and PLA can relax over time.

![Cutaway view of the cord seated between the flexible jaws behind the plug stop](silk-v2/views/detail.jpg)

**Optional fit test.** The [0.4 mm green silk test project](silk-v2/prints/Foothold-Cable-Grip2-Smooth-04.3mf) uses the default 2.05 mm jaw gap and the Smooth PEI preset. Match the plate setting to your surface before slicing. Allow about 21 minutes and 2.9 g. For another surface, nozzle or material, slice [Cable-fit-test.stl](silk-v2/models/Cable-fit-test.stl) with your case settings. Both versions print two short sections of the actual shells on a 40 × 14 mm footprint. These pieces stay off the main plate and are never installed.

1. Press a straight length of the unpowered cord into the flared jaws on the taller piece.
2. Turn the shorter piece over and line up the two half-round openings. Hold the halves together by hand. The test section omits the case latches.
3. Check that the outside edges meet, the jacket stays round and the cable resists a light slide. If you see a gap, whitening, a nick or a deep pinch, stop. Try another cable or increase the jaw gap. If the cable slips freely, try a smaller gap.

## Install the Pi

![Tray with a headerless board clipped over all four mounting posts, microSD at right and power cord at back](silk-v2/views/inside.jpg)

1. With power disconnected, insert the microSD card and plug the lead into **PWR IN**, the outer micro-USB socket. The data socket stays empty.
2. Face the rear cable notch away from you. Set the board components up, microSD to your right and GPIO holes closest to you. Line up the four holes with the tapered pins. Press gently beside the holes until the four short edge clips seat. Stop if the board bows.
3. Lay the jacket into the inner half-round opening, press it between the jaws and check it sits in the rear notch. Keep the boot clear of the grip and leave the plug unstressed.
4. Line up the lid opening with the cable and press over the four side latches until the seam is even. Check the plug is seated before connecting power. Leave all three vented faces clear.
5. To reopen, disconnect power. Find the small notch at the center of each side seam. The arrows point to these notches on marked trays. Ease the lid up with a thin plastic pick, one side at a time. To remove the board, release the short clips beside its mounting holes and lift evenly off the pins.

The 25 lower slots and three rows of 15 lid vents provide a passive airflow path. Every slot measures 5.6 × 1.9 mm. Each lid row matches the front row on a 3.65 mm pitch. The lid has about 444 mm² of open area. The board stands 8 mm above the tray floor. The model allows 7.95 mm above a 1.65 mm PCB, leaving 3.55 mm over a 4.4 mm component. Tall headers, add-on boards and external access to HDMI, camera or USB data are outside this design. Open the lid to access the card.

## Rebuild the current files

From this directory, use [uv](https://docs.astral.sh/uv/) and Bambu Studio 2.9. Keep `docs/foothold.svg` in its original location.

```sh
uv run --python 3.12 plate.py --out /tmp/foothold-case
```

[The plate generator](plate.py) builds the three STLs and the three-color Bambu project. It checks the board and cable clearances, all four travel stops, inlay volumes and print orientation. It dry-slices the project locally to check the plate bounds, tower clearance and filament assignments. Add `--stl-only` to skip Bambu Studio. The defaults use the macOS installation. Override `--app` and `--profiles` for another location.

### Replace one half

The [lid](replacement_lid.py) and [base](replacement_base.py) can each be rebuilt as an individual black, white and lime project. Their default dimensions match the combined plate.

```sh
uv run --python 3.12 replacement_lid.py --out /tmp/foothold-lid --project
uv run --python 3.12 replacement_base.py --out /tmp/foothold-base --project
```

| Lid and tray | Front-to-back travel | Side-to-side travel |
| --- | ---: | ---: |
| Original Grip 2 pair | 0.64 mm | 0.64 mm |
| Revised lid on Grip 2 tray | 0.44 mm | 0.54 mm |
| Revised lid and tray | 0.34 mm | 0.34 mm |

Each tick takes up 0.05 mm at each opposing face, or 0.10 mm of total travel. The lid lip uses `--depth-ticks 2 --side-ticks 1`. The four flats on the tray rim add `--depth-ticks 1 --side-ticks 2`. Both scripts accept 0, 1 or 2 on each axis. The catches and cable grip stay in the same place. The travel figures describe the CAD model. Actual play depends on the cooled parts.

## Earlier silk green case

<details>
<summary>Grip 2 projects for smooth or textured plates and 0.2 or 0.4 mm nozzles</summary>

![Silk green case with the Foothold wordmark at the front and three rows of slots at the rear](silk/views/hero.jpg)

These projects use the earlier fit. The cable grip matches the current case.

Match the surface on your printer. Open one file **as a project** in Bambu Studio for the A1 mini. Keep the two objects in place. Both exterior faces are down and both sets of internal features point up. The shells occupy 170 × 92 mm including the 6 mm gap. Multicolor projects leave room behind them for the prime tower.

| Surface · nozzle | Three colors · AMS lite | Four colors · AMS lite | Single color |
| --- | --- | --- | --- |
| Smooth PEI · 0.4 mm | [3 h 01 min · 59.1 g](silk-v2/prints/Foothold-Grip2-Smooth-Trio-0.4.3mf) | [3 h 05 min · 59.8 g](silk-v2/prints/Foothold-Grip2-Smooth-AMS-0.4.3mf) | [2 h 51 min · 57.0 g](silk-v2/prints/Foothold-Grip2-Smooth-Mono-0.4.3mf) |
| Smooth PEI · 0.2 mm | [11 h 01 min · 56.3 g](silk-v2/prints/Foothold-Grip2-Smooth-Trio-0.2.3mf) | [11 h 27 min · 58.1 g](silk-v2/prints/Foothold-Grip2-Smooth-AMS-0.2.3mf) | [10 h 08 min · 52.4 g](silk-v2/prints/Foothold-Grip2-Smooth-Mono-0.2.3mf) |
| Textured PEI · 0.4 mm | [3 h 01 min · 59.1 g](silk-v2/prints/Foothold-Grip2-Textured-Trio-0.4.3mf) | [3 h 05 min · 59.8 g](silk-v2/prints/Foothold-Grip2-Textured-AMS-0.4.3mf) | [2 h 51 min · 57.0 g](silk-v2/prints/Foothold-Grip2-Textured-Mono-0.4.3mf) |
| Textured PEI · 0.2 mm | [11 h 01 min · 56.3 g](silk-v2/prints/Foothold-Grip2-Textured-Trio-0.2.3mf) | [11 h 27 min · 58.1 g](silk-v2/prints/Foothold-Grip2-Textured-AMS-0.2.3mf) | [10 h 08 min · 52.4 g](silk-v2/prints/Foothold-Grip2-Textured-Mono-0.2.3mf) |

For a [Bambu 3D Effect Plate](https://bambulab-eu.myshopify.com/en-at/products/bambu-3d-effect-plate), use **Smooth PEI / High Temp Plate**. On a smooth holographic surface, the pattern transfers to the two exterior faces. For third-party plates, follow the plate maker’s settings. Each file specifies the surface on the individual plate. Studio can show a different global default, so confirm the plate in the **Send print job** dialog.

**Choose three colors for the same lid with fewer filament changes.** The two multicolor projects differ only on the underside. The three-color version prints the inner arrows and power rails in white. The four-color version uses black for those details.

Times and weights are Bambu Studio 2.9.2.65 estimates. All projects use 20% gyroid infill. The 0.2 mm nozzle uses 0.10 mm layers and six walls. The 0.4 mm nozzle uses 0.20 mm layers and four walls. Check the actual plate, installed nozzle, spool assignments and first-layer preview before printing. Re-slice locally. The files contain no sliced print job.

| Project filament | Suggested AMS lite slot | Material | Visible detail |
| --- | --- | --- | --- |
| 1 | A1 | Inland green silk PLA | Tray, lid, clips, posts and cable grip |
| 2 | A2 | Polymaker white silk PLA | Lettering, inner stroke and power symbol |
| 3 | A3 | Inland LulzBot green matte PLA | Outer logo stroke, logo dot and outer arrows |
| 4 | A4 | Black PLA | Optional inner arrows and rails beside the power symbol |

**For 0.2 mm**, this version of Bambu Studio has no A1 mini Generic PLA Silk preset at that diameter. All slots start from Generic PLA at 1.6 mm³/s maximum. Check both silk spools for nozzle compatibility and tune temperature and flow for those spools. The 0.4 mm project uses Generic PLA Silk for the two silks. Monochrome uses the green silk in A1. Test the clips and jaws gently in your chosen material before relying on them.

| Recessed single-color lid | Underside of the four-color tray |
| --- | --- |
| ![Single-color version with the lettering and mark recessed](silk/views/mono.jpg) | ![Power mark at the cable exit and arrows pointing at the opening slots](silk/views/back.jpg) |

The accents are flush with the surface and occupy only the first 0.4 mm. The 0.4 mm projects use four filament changes for three colors and six for four colors. The 0.2 mm projects use eight and thirteen, respectively. Monochrome leaves the logo and underside details recessed.

### Rebuild the earlier files

- The [CadQuery source](case.py) generates `silk-v2/models/Foothold.step` with the two shells and their color regions in the assembled position. Run the first command below to generate the STEP file locally. The board and cable are reference dimensions.
- [Base.stl](silk-v2/models/Base.stl) and [Lid.stl](silk-v2/models/Lid.stl) are ready for monochrome printing in millimeters. For manual multicolor import, group each shell with its matching `-white` and `-lime` meshes. Also include `Base-black.stl` with the tray, assigning it to white or black. Preserve relative coordinates. These five accent meshes fill the recesses during printing.
- The [project generator](bambu.py) uses Bambu Studio's own local profiles. Its default paths are for macOS. Set `--app` and `--profiles` for another installation.

From this directory, use [uv](https://docs.astral.sh/uv/) to regenerate the models and the case projects in `silk-v2/`. Add `--plate smooth` or `--plate textured` to the second command to build a single set. Keep `docs/foothold.svg` in its original location. The separate fixture project preserves the stock gap. For a custom grip, slice the regenerated `Cable-fit-test.stl`.

```sh
uv run --python 3.12 case.py
uv run --python 3.12 bambu.py
```

The unloaded jaw gap is 2.05 mm. For a thicker jacket, try `uv run --python 3.12 case.py --gap 2.35 --out trial` and print the test section from `trial/` first. The allowed gap range is 1.8–2.8 mm. The independent `--ease` option reduces the projection of both board clips and shell latches by the given millimeters, from −0.10 to +0.20, default 0. After choosing dimensions, rerun `case.py` with those options and the default output directory, followed by `bambu.py`.

The generator checks solid validity, closed print meshes, inlay volumes, shell and hardware clearances, room for the grip to spread, and the STEP round trip. The hardware checks use simplified envelopes and exclude the intentional grip interference. The project generator reopens and dry-slices each saved project, checks both objects and filament assignments, and checks plate limits and prime tower separation. These checks do not measure spring force or heat.

For repository contributions, review generated files and record their exact paths and digests in `scripts/guard-push.cjs`. Use fresh paths for revised binary files so older commits remain verifiable. The `silk/` directory in the repository contains the original, thinner grip. The earlier black case with the hexagonal grille remains in the original `prints/`, `views/` and `models/` directories in the repository.

</details>

## Design sources

- Mounting geometry follows the Raspberry Pi [Zero W drawing](https://pip.raspberrypi.com/documents/RP-008367-DS) and [Zero 2 W drawing](https://pip.raspberrypi.com/documents/RP-008358-DS). The 65 × 30 mm board sits on a 58 × 23 mm hole pattern.
- The post layout and ramp catches adapt Rui Carmo’s [OpenSCAD PiKVM case](https://github.com/rcarmo/openscad-pikvm-case/blob/master/case.scad) to CadQuery, with tapered pins, independent PCB clips and hidden lid catches. The [original MIT notice](LICENSE-Rui-Carmo.txt) accompanies that work. Foothold's own work follows the [repository license](../../LICENSE).
- [Maxim7745’s split cable grip](https://www.printables.com/model/364723-xt60-grip-and-wire-strain-relief) and [icotek’s split cable glands](https://www.icotek.com/en-us/products/cable-glands) informed the split around a pre-terminated lead. This case uses its own integral jaws.
- [LeoSpacelab’s solder fume extractor](https://makerworld.com/en/models/3588701-solder-fume-extractor-easy-cheap) inspired the first enclosure. This revision repeats the front vents across the lid and uses the SVG’s signal and wordmark groups. The generator resolves the curves, circles and strokes with svgelements and Shapely. No font installation is needed.
