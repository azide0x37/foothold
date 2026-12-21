# Foothold · Pi Zero case

A 92 × 82 × 22 mm snap-fit enclosure for a **headerless Raspberry Pi Zero W or Zero 2 W**. The plug stays inside and only the power cord comes out. One plate makes the tray and lid, including all clips and the cable grip. No screws, separate inserts, glue or supports.

![Four-color Foothold enclosure with a green-framed grille and the power cable exiting the back](views/hero.jpg)

**First-fit prototype.** The CAD and slices passed the checks below. Clip force, cable retention, cooling and the finish of each filament still need a physical print. Images are renders of the print meshes with an illustrative board, cable and jaw deflection.

## Choose a plate

Open one file **as a project** in Bambu Studio for the A1 mini. Keep the two objects in place. Both exterior faces are down and both sets of internal features point up. The shells occupy 170 × 92 mm including the 6 mm gap. Four-color projects leave room behind them for the prime tower.

| Nozzle · layer | Four colors with AMS lite | Single color |
| --- | --- | --- |
| 0.2 mm · 0.10 mm | [Fine · 11 h 19 min · 56.1 g](prints/Foothold-AMS-0.2.3mf) | [Fine · 10 h 07 min · 51.1 g](prints/Foothold-Mono-0.2.3mf) |
| 0.4 mm · 0.20 mm | [Standard · 2 h 41 min · 58.0 g](prints/Foothold-AMS-0.4.3mf) | [Standard · 2 h 28 min · 55.3 g](prints/Foothold-Mono-0.4.3mf) |

Times and weights are Bambu Studio 2.9.2.65 estimates. The projects use a textured PEI plate, 20% gyroid infill and six walls with the 0.2 mm nozzle or four walls with the 0.4 mm nozzle. Check the actual plate, installed nozzle, spool assignments and first-layer preview before printing. Re-slice locally. The files contain no sliced print job.

| Project filament | Suggested AMS lite slot | Material | Visible detail |
| --- | --- | --- | --- |
| 1 | A1 | Inland green silk PLA | Grille frame, outer logo stroke, underside arrows and rails |
| 2 | A2 | Polymaker white silk PLA | Lettering, inner stroke and power symbol |
| 3 | A3 | Inland LulzBot green matte PLA | Logo dot and outer arrows |
| 4 | A4 | Black PLA | Both shells, latches, posts and flexible jaws |

**For 0.2 mm**, this version of Bambu Studio has no A1 mini Generic PLA Silk preset at that diameter. All four slots start from Generic PLA at 1.6 mm³/s maximum. Check both silk spools for nozzle compatibility and tune temperature and flow for those spools. The 0.4 mm project uses Generic PLA Silk for the two silks. Use standard black PLA for the structural parts. Monochrome uses one filament, which you can map to A4.

| Recessed single-color lid | Underside of the four-color tray |
| --- | --- |
| ![Single-color version with the logo and rail recessed](views/mono.jpg) | ![Power mark at the cable exit and arrows pointing at the opening slots](views/back.jpg) |

Color is confined to the first 0.4 mm of both parts. That takes four fine layers or two standard layers, with 12 or 6 filament changes respectively. The monochrome version leaves those recesses open.

## Check the cable first

Choose a **straight micro-USB power plug**. With the plug seated, allow up to **14 mm wide × 10 mm thick × 30 mm long** for the molded body and boot. Measure length from the edge of the PCB to the start of the round, flexible jacket. Flat, right-angle and long rigid boots may interfere.

The target jacket diameter is **2.4–4.4 mm**. Two flexible leaves rise from the tray and grip the cord from the sides. The lid closes over a split 5.2 mm inner opening and a flared outer exit. A plug wider than the inner opening stays captive even if it comes unplugged. The grip is for ordinary handling. A hard tug can still pull the plug out of the Pi, and PLA can relax over time.

![Cutaway view of the cord seated between the flexible jaws behind the plug stop](views/detail.jpg)

**Optional fit test.** Print [Cable-fit-test.stl](models/Cable-fit-test.stl) in the structural PLA using the same orientation and settings as the case. It contains two short sections of the actual shells on a 40 × 14 mm footprint. The fine test slice took an estimated 50 minutes and 2.7 g. These pieces stay off the main plate and are never installed.

1. Press a straight length of the unpowered cord into the flared jaws on the taller piece.
2. Turn the shorter piece over and line up the two half-round openings. Hold the halves together by hand. The test section omits the case latches.
3. Check that the outside edges meet, the jacket stays round and the cable resists a light slide. If you see a gap, whitening, a nick or a deep pinch, stop. Try another cable or increase the jaw gap. If the cable slips freely, try a smaller gap.

## Install the Pi

![Tray with a headerless board clipped over all four mounting posts, microSD at right and power cord at back](views/inside.jpg)

1. With power disconnected, insert the microSD card and plug the lead into **PWR IN**, the outer micro-USB socket. The data socket stays empty.
2. Face the rear cable notch away from you. Set the board components up, microSD to your right and GPIO holes closest to you. Line up the four holes with the tapered pins. Press gently beside the holes until the four short edge clips seat. Stop if the board bows.
3. Lay the jacket into the inner half-round opening, press it between the jaws and check it sits in the rear notch. Keep the boot clear of the grip and leave the plug unstressed.
4. Line up the lid opening with the cable and press over the four side latches until the seam is even. Check the plug is seated before connecting power. Leave the top grille and the front and rear slots clear.
5. To reopen, disconnect power. Follow the underside arrows to the center of each side seam. Ease the lid up with a thin plastic pick, one side at a time. To remove the board, release the short clips beside its mounting holes and lift evenly off the pins.

The 25 lower slots and 80 top hexagons provide a passive airflow path. The board stands 8 mm above the tray floor. The model allows 7.95 mm above a 1.65 mm PCB, leaving 3.55 mm over a 4.4 mm component. Tall headers, add-on boards and external access to HDMI, camera or USB data are outside this design. Open the lid to access the card.

## Edit or rebuild

- The [CadQuery source](case.py) generates `models/Foothold.step` with the two shells and their color regions in the assembled position. The full download includes this STEP export. In a source checkout, generate it locally with the first command below. The board and cable are reference dimensions.
- [Base.stl](models/Base.stl) and [Lid.stl](models/Lid.stl) are ready for monochrome printing in millimeters. For manual multicolor import, load each shell with its matching `-emerald`, `-white` and `-lime` STLs as parts of one object, preserving relative coordinates. The six accent meshes fill the recesses during printing.
- The [project generator](bambu.py) uses Bambu Studio's own local profiles. Its default paths are for macOS. Set `--app` and `--profiles` for another installation.

From this directory, use [uv](https://docs.astral.sh/uv/) to regenerate the models and then the four projects. Both commands overwrite their corresponding generated files.

```sh
uv run --python 3.12 case.py
uv run --python 3.12 bambu.py
```

The unloaded jaw gap is 2.05 mm. For a thicker jacket, try `uv run --python 3.12 case.py --gap 2.35 --out trial` and print the test section from `trial/` first. The allowed gap range is 1.8–2.8 mm. The independent `--ease` option reduces the projection of both board clips and shell latches by the given millimeters, from −0.10 to +0.20, default 0. After choosing dimensions, rerun `case.py` with those options and the default output directory, followed by `bambu.py`.

The generator checks solid validity, closed print meshes, inlay volumes, shell and hardware clearances, room for the grip to spread, and the STEP round trip. The hardware checks use simplified envelopes and exclude the intentional grip interference. The project generator reopens and dry-slices each saved project, checks both objects and filament assignments, and checks plate limits and prime tower separation. These checks do not measure spring force or heat.

For repository contributions, review regenerated binary assets before updating the exact path and digest entries in `scripts/guard-push.cjs`. Generated CAD and 3MF exports can differ byte for byte between builds.

## Design sources

- Mounting geometry follows the Raspberry Pi [Zero W drawing](https://pip.raspberrypi.com/documents/RP-008367-DS) and [Zero 2 W drawing](https://pip.raspberrypi.com/documents/RP-008358-DS). The 65 × 30 mm board sits on a 58 × 23 mm hole pattern.
- The post layout and ramp catches adapt Rui Carmo’s [OpenSCAD PiKVM case](https://github.com/rcarmo/openscad-pikvm-case/blob/master/case.scad) to CadQuery, with tapered pins, independent PCB clips and hidden lid catches. The [original MIT notice](LICENSE-Rui-Carmo.txt) accompanies that work. Foothold's own work follows the [repository license](../../LICENSE).
- [Maxim7745’s split cable grip](https://www.printables.com/model/364723-xt60-grip-and-wire-strain-relief) and [icotek’s split cable glands](https://www.icotek.com/en-us/products/cable-glands) informed the split around a pre-terminated lead. This case uses its own integral jaws.
- [LeoSpacelab’s solder fume extractor](https://makerworld.com/en/models/3588701-solder-fume-extractor-easy-cheap) inspired the hexagonal grille and clipped accent rails. The mark follows [Foothold’s portal icon](../../internal/portal/web/mark.svg). The lettering is drawn in the generator.
