# /// script
# requires-python = ">=3.12,<3.13"
# dependencies = ["cadquery==2.6.1", "trimesh==5.2.5", "shapely==2.1.2", "svgelements==1.9.6"]
# ///
"""Make a replacement lid for the Grip 2 tray. Optionally dry-slice the A1 mini project."""
import argparse
from pathlib import Path
import tempfile

import bambu
import case


def generate(path, side, depth):
    path.mkdir(parents=True, exist_ok=True)
    lid = case.cap(side_ticks=side, depth_ticks=depth)
    artwork = case.logo()
    inlays = []
    for name, pieces in artwork.items():
        inlays.extend(pieces)
        case.export(case.cq.Compound.makeCompound(pieces), name, path, False)
    shell = case.remove(lid, inlays)
    if abs(shell.Volume() + sum(v.Volume() for v in inlays) - lid.Volume()) > 0.001:
        raise ValueError("Lid artwork does not fill the recess")
    case.export(shell, "Lid", path)
    tray = case.base(0, 2.05)
    case.check_fit(tray, shell, 2.05)
    # Measure the actual straight portions where the lip overlaps the tray.
    gauge = case.box(100, 100, 0.25, 0, 0, 12.2)
    lip = shell.intersect(gauge).BoundingBox()
    x_play = case.W - 2*case.WALL - lip.xlen
    y_play = case.D - 2*case.WALL - lip.ylen
    for value, ticks in [(x_play, side), (y_play, depth)]:
        if abs(value - (0.64-0.1*ticks)) > 1e-4:
            raise ValueError("Unexpected locating lip envelope")
    print(f"Total side travel {x_play:.2f} mm, front/back {y_play:.2f} mm")
    # Exercise each axis just inside its stops against the original tray.
    for axis, play in [((1, 0, 0), x_play), ((0, 1, 0), y_play)]:
        for sign in (-1, 1):
            for delta in (-0.01, 0.01):
                shift = tuple(a*sign*(play/2+delta) for a in axis)
                contact = tray.intersect(shell.translate(shift)).Volume()
                if (contact > 1e-5) != (delta > 0):
                    raise ValueError(f"Unexpected contact at {shift}: {contact}")
    print("Verified all four lip stops on the unchanged tray.")
    model = case.cq.Assembly(name="Foothold-Lid")
    model.add(shell, name="Lid", color=case.cq.Color(.018, .018, .018))
    for name, parts in artwork.items():
        rgb = (.7, .8, .033) if name.endswith("lime") else (.91, .9, .87)
        model.add(case.cq.Compound.makeCompound(parts), name=name, color=case.cq.Color(*rgb))
    step = path / "Lid.step"
    model.export(str(step))
    result = case.cq.importers.importStep(str(step)).val()
    if not result.isValid() or len(result.Solids()) != 1 + len(inlays):
        raise ValueError("Invalid STEP export")


def project(folder, side, depth, app, profiles):
    params = ("0.4", 3, "smooth")
    out = folder / f"Foothold-Black-Lid-Y{depth}-X{side}-0.4.3mf"
    with tempfile.TemporaryDirectory(prefix="foothold-lid-") as wd:
        temp = Path(wd)
        file = bambu.create((app, profiles), temp, *params, replacement="Lid", folder=folder)
        bambu.inspect_3mf(file, *params, replacement="Lid")
        sec, grams, swaps = bambu.slice_test(app, temp, file, *params, replacement="Lid")
        out.write_bytes(file.read_bytes())
        print(f"{out.name}  {sec}s  {grams:.2f}g  {swaps} changes")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--out", type=Path, required=True, help="Write meshes to OUT/models")
    parser.add_argument("--project", action="store_true", help="Build and check the 0.4 mm plate")
    parser.add_argument("--app", type=Path, default=bambu.DEFAULT / "MacOS/BambuStudio")
    parser.add_argument("--profiles", type=Path, default=bambu.DEFAULT / "Resources/profiles/BBL")
    parser.add_argument("--side-ticks", type=int, default=1, choices=[0,1,2])
    parser.add_argument("--depth-ticks", type=int, default=2, choices=[0,1,2])
    args = parser.parse_args()
    output = args.out.resolve()
    generate(output / "models", args.side_ticks, args.depth_ticks)
    if args.project:
        project(output, args.side_ticks, args.depth_ticks, args.app.resolve(), args.profiles.resolve())
