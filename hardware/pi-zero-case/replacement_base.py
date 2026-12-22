# /// script
# requires-python = ">=3.12,<3.13"
# dependencies = ["cadquery==2.6.1", "trimesh==5.2.5", "shapely==2.1.2", "svgelements==1.9.6"]
# ///
"""Build a black Grip 2 base for the existing Y2 X1 lid, with optional local slicing."""
import argparse
from pathlib import Path
import tempfile

import bambu
import case


def tray(side, depth):
    """Thicken the inside flats above the vents, leaving all moving parts stock."""
    if side not in (0, 1, 2) or depth not in (0, 1, 2):
        raise ValueError("Use 0, 1 or 2 ticks per axis")
    original = case.base(0, 2.05)
    # The lid lip extends down to Z=11.2. Integrate each land into 0.6 mm
    # of existing wall. Stop before the snaps, corner arcs and cable cutout.
    x = case.W/2 - case.WALL
    y = case.D/2 - case.WALL
    dx, dy = 0.05*side, 0.05*depth
    lands = []
    if dx:
        for sign in (-1, 1):
            lands.append(case.box(0.6+dx, 24, 2, sign*(x+(0.6-dx)/2), 0, case.SPLIT-2))
    if dy:
        for sign, lo in [(-1, -30), (1, -10)]:
            lands.append(case.box(30-lo, 0.6+dy, 2, (30+lo)/2, sign*(y+(0.6-dy)/2), case.SPLIT-2))
    shell = case.unite(original, lands) if lands else original
    expected = 2*(48*dx + 100*dy)
    if abs(shell.Volume() - original.Volume() - expected) > 0.001:
        raise ValueError("Unexpected change outside the four inner flats")
    return shell


def check_travel(base, lid, side, depth):
    # The Y2 X1 lid has 0.54 mm / 0.44 mm travel on the original tray.
    for index, (name, travel) in enumerate([("X", 0.54-0.1*side), ("Y", 0.44-0.1*depth)]):
        for sign in (-1, 1):
            for delta in (-0.01, 0.01):
                shift = [0, 0, 0]
                shift[index] = sign*(travel/2+delta)
                volume = base.intersect(lid.translate(tuple(shift))).Volume()
                if (volume > 1e-5) != (delta > 0):
                    raise ValueError(f"Unexpected contact at {shift}: {volume}")
        print(f"Checked both {name} stops, {travel:.2f} mm total nominal travel")


def generate(folder, side, depth):
    folder.mkdir(parents=True, exist_ok=True)
    body = tray(side, depth)
    artwork = case.underside()
    pieces = [piece for group in artwork.values() for piece in group]
    base = case.remove(body, pieces)
    if abs(base.Volume() + sum(p.Volume() for p in pieces) - body.Volume()) > 0.001:
        raise ValueError("Base inlay volume mismatch")
    case.export(base, "Base", folder)
    model = case.cq.Assembly(name="Foothold-Base")
    model.add(base, name="Base", color=case.cq.Color(.018, .018, .018))
    for name, parts in artwork.items():
        region = case.cq.Compound.makeCompound(parts)
        case.export(region, name, folder, False)
        # Base-black is the historical mesh name for the secondary arrows
        # and rails. Both are white in the three-color project.
        lime = name.endswith("lime")
        rgb = (.70, .80, .033) if lime else (.91, .90, .87)
        model.add(region, name=name if lime else name.replace("black", "rails-white"),
                  color=case.cq.Color(*rgb))
    lid = case.cap(side_ticks=1, depth_ticks=2)
    case.check_fit(base, lid, 2.05)
    check_travel(base, lid, side, depth)
    dest = folder / "Base.step"
    model.export(str(dest))
    step = case.cq.importers.importStep(str(dest)).val()
    if not step.isValid() or len(step.Solids()) != 1+len(pieces):
        raise ValueError("Invalid STEP export")
    print("STEP round trip passed")


def project(folder, side, depth, app, profiles):
    params = ("0.4", 3, "smooth")
    out = folder / f"Foothold-Black-Base-Y{depth}-X{side}-0.4.3mf"
    with tempfile.TemporaryDirectory(prefix="foothold-base-slice-") as wd:
        temp = Path(wd)
        file = bambu.create((app, profiles), temp, *params, replacement="Base", folder=folder)
        bambu.inspect_3mf(file, *params, replacement="Base")
        sec, grams, swaps = bambu.slice_test(app, temp, file, *params, replacement="Base")
        out.write_bytes(file.read_bytes())
        print(f"{out.name}  {sec}s  {grams:.2f}g  {swaps} changes")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--out", type=Path, required=True, help="Write meshes to OUT/models")
    parser.add_argument("--project", action="store_true", help="Make and test a smooth A1 mini 0.4 mm plate")
    parser.add_argument("--app", type=Path, default=bambu.DEFAULT / "MacOS/BambuStudio")
    parser.add_argument("--profiles", type=Path, default=bambu.DEFAULT / "Resources/profiles/BBL")
    parser.add_argument("--side-ticks", type=int, default=2, choices=[0, 1, 2])
    parser.add_argument("--depth-ticks", type=int, default=1, choices=[0, 1, 2])
    args = parser.parse_args()
    output = args.out.resolve()
    generate(output / "models", args.side_ticks, args.depth_ticks)
    if args.project:
        project(output, args.side_ticks, args.depth_ticks, args.app.resolve(), args.profiles.resolve())
