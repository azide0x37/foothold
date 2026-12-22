# /// script
# requires-python = ">=3.12,<3.13"
# dependencies = ["cadquery==2.6.1", "trimesh==5.2.5", "shapely==2.1.2", "svgelements==1.9.6"]
# ///
"""Generate the Foothold enclosure, in mm. Run with uv and Python 3.12.

The four-post layout and opposing prism catches are adapted from Rui Carmo's
openscad-pikvm-case (MIT, see LICENSE-Rui-Carmo.txt). All coordinates are in
assembled space until plate(). Viewed from above, the cord exits towards +Y.
"""
import argparse
import io
from pathlib import Path
import xml.etree.ElementTree as ET

import cadquery as cq
import trimesh
from shapely import LineString, Point, union_all
from svgelements import SVG, Circle, Line, Move, Path as SVGPath

W, D, R = 92, 82, 14
WALL, FLOOR, SPLIT, H, DECK = 2.4, 2, 13, 22, 19.6
PCB_Z, PCB_Y = 10, -16
PWR = 65/2 - 54
CLIP_Y = (-26.9, -5.1)
INK = 0.4


def box(dx, dy, h, x, y, z):
    """Bottom at z, centred in x and y."""
    return cq.Solid.makeBox(dx, dy, h, (x-dx/2, y-dy/2, z))


def cyl(r, h, x, y, z):
    return cq.Solid.makeCylinder(r, h, (x, y, z))


def through_y(x, y, z, r, length):
    return cq.Solid.makeCylinder(r, length, (x, y, z), (0, 1, 0))


def roundbox(w, d, r, low, high):
    return (cq.Workplane().box(w, d, high-low, centered=(True, True, False))
            .edges("|Z").fillet(r).translate((0, 0, low)))


def rounded(inset, low, high):
    return roundbox(W-2*inset, D-2*inset, R-inset, low, high)


def prism(xz, y, width):
    return (cq.Workplane("XZ", origin=(0, y+width/2, 0)).polyline(xz)
            .close().extrude(width).val())


def flip_x(s, side):
    return s if side > 0 else s.mirror("YZ")


def unite(s, additions):
    return s.fuse(*additions).clean()


def remove(s, tools):
    return s.cut(*tools).clean()


SLOT_LENGTH, SLOT_WIDTH, SLOT_PITCH = 5.6, 1.9, 3.65
VENT_ROWS = (8.25, 15.60, 22.95)
LOGO_WIDTH, LOGO_Y = 64, -15.6


def slot(plane, origin):
    return (cq.Workplane(plane, origin=origin)
            .slot2D(SLOT_LENGTH, SLOT_WIDTH, 90).extrude(4).val())


def vents():
    # Three full copies of the front row. Leave the rear plug stop intact.
    for y in VENT_ROWS:
        for j in range(-7, 8):
            yield slot("XY", (j*SLOT_PITCH, y, DECK-0.5))


def slab(points, z, h=INK):
    return cq.Workplane("XY", origin=(0, 0, z)).polyline(points).close().extrude(h).val()


def logo():
    """Read the icon and lettering directly from the repository's banner."""
    source = Path(__file__).resolve().parents[2] / "docs/foothold.svg"
    svg = ET.parse(source).getroot()
    # Retain the circle definition used by the letters and the two logo
    # groups. Exclude the banner background and the landscape illustration.
    keep = svg.findall("{*}g")[:2]
    for node in list(svg):
        if node not in keep and not node.tag.endswith("defs"):
            svg.remove(node)
    inks = {"#bcfb60": [], "#fcfff6": []}
    shapes = SVG.parse(io.BytesIO(ET.tostring(svg)))
    for s in shapes.elements():
        if isinstance(s, Circle):
            center = Point(s.cx, s.cy)
            if s.fill.value is not None:
                inks[str(s.fill)].append(center.buffer(s.rx, quad_segs=32))
            else:
                half = s.stroke_width/2
                ring = center.buffer(s.rx+half, quad_segs=32).difference(
                    center.buffer(s.rx-half, quad_segs=32))
                inks[str(s.stroke)].append(ring)
        elif isinstance(s, SVGPath):
            for part in s.as_subpaths():
                points = []
                for seg in part:
                    if isinstance(seg, Move):
                        points.append(tuple(seg.end))
                    else:
                        n = 1 if isinstance(seg, Line) else 40
                        points.extend(tuple(seg.point(i/n)) for i in range(1, n+1))
                inks[str(s.stroke)].append(LineString(points).buffer(
                    s.stroke_width/2, quad_segs=24, cap_style="round", join_style="round"))

    bounds = union_all([item for group in inks.values() for item in group]).bounds
    x0, y0, x1, y1 = bounds
    scale = LOGO_WIDTH/(x1-x0)

    def wire(ring):
        pts = [((x-(x0+x1)/2)*scale, LOGO_Y-(y-(y0+y1)/2)*scale, H-INK)
               for x, y in list(ring.coords)[:-1]]
        return cq.Wire.makePolygon(pts, close=True)

    def regions(color, count):
        # Less than 0.01 mm contour simplification in the printed part.
        p = union_all(inks[color]).simplify(0.007/scale)
        if not p.is_valid or len(p.geoms) != count:
            raise ValueError("Check the logo shapes in docs/foothold.svg")
        return [cq.Solid.extrudeLinear(wire(poly.exterior),
                                       [wire(i) for i in poly.interiors],
                                       (0, 0, INK)) for poly in p.geoms]

    return {"Lid-lime": regions("#bcfb60", 2), "Lid-white": regions("#fcfff6", 9)}


def underside():
    # Paired chevrons point to pry slots. A small bolt marks the power side.
    main, small, flash = [], [], []
    for side in (-1, 1):
        for group, x in [(main, 34), (small, 38)]:
            group.append(slab([(side*(x+u), v) for u, v in
                               [(-2, -4), (0, -4), (2.65, 0),
                                (0, 4), (-2, 4), (0.65, 0)]], 0))
    flash.append(slab([(PWR+x, 30+y) for x, y in
                       [(-0.2, -4.8), (2.9, 0.4), (0.4, 0.4), (1.6, 4.7),
                        (0.1, 4.7), (-2.8, -0.9), (-0.6, -0.9)]], 0))
    for x in (-6, 6):
        main.append(box(1.3, 8, INK, PWR+x, 30, 0))
    return {"Base-black": main, "Base-white": flash, "Base-lime": small}


def intake(x, y):
    return slot("XZ", (x, y+2, 7.3))


def post(x, y):
    # Rotated 58 x 23 pattern from pi_standoffs(). Tapered locating pin.
    return unite(cyl(2.55, PCB_Z-1.8, x, y, 1.8), [
        cq.Solid.makeCone(3.65, 2.55, 1.2, (x, y, FLOOR)),
        cyl(1.11, 1.52, x, y, PCB_Z),
        cq.Solid.makeCone(1.11, 0.75, 0.48, (x, y, PCB_Z+1.52))])


def edge_clip(y, ease):
    # Nose only touches the edge of a bare board near a mounting pad.
    # The relief behind the clip is open for a fingernail on disassembly.
    return prism([(32.80, 1.8), (35.20, 1.8), (35.20, 2.0), (34, 3.2),
                  (34, 14.05), (32.80, 14.05), (32.0+ease, 12.55),
                  (32.0+ease, 12.27), (32.80, 11.57)], y, 3.9)


def latch(y, ease):
    # Reproportioned catch_tab() and catch_inset(). A longer beam, a ramp
    # on each side of the nose and a blind socket replace the exposed latch.
    return prism([(39.98, 1.8), (43.18, 1.8), (43.18, 15.63),
                  (44.30-ease, 16.50), (44.30-ease, 16.75),
                  (43.18, 18.35), (41.58, 18.35), (41.58, 3.60),
                  (39.98, 2.0)], y, 7.0)


def keyway(y):
    return prism([(42.5, 15.57), (44.72, 15.57),
                  (44.72, 17.08), (43.45, 18.58), (42.5, 18.58)], y, 8.0)


def jaws(gap):
    # Tapered lead-ins guide the cable between mirrored cantilevers. There
    # is space behind each leaf for the jacket to spread them outwards.
    # The far end of each jaw is free. Print upright as part of the tray.
    for side in (-1, 1):
        u = gap/2
        # Add 0.50 mm to the outside along the entire leaf, including
        # its root and flared tip. Keep the tested cable surfaces fixed.
        outside = u+2.25
        profile = [(u+0.75, 1.8), (outside+0.8, 1.8), (outside+0.8, 2.0),
                   (outside, 2.8), (outside, 13.95), (outside+0.95, 15.9),
                   (outside+0.95, 16.5), (u+1.70, 16.5), (u, 13.95),
                   (u, 12.45), (u+0.75, 10.80)]
        leaf = prism([(PWR+side*x, z) for x, z in profile], 34.90, 5.6)
        # Round the four transitions that could contact the cable.
        sel = [e for e in leaf.Edges() if abs(e.Center().x-PWR)-u < 0.01]
        yield leaf.fillet(0.38, sel)


def throat(top):
    # Together the two U-shaped gates form the inner plug stop. A separate
    # flared outer opening at the seam keeps the jacket off sharp edges.
    lo, hi = (SPLIT+0.12, DECK+0.1) if top else (FLOOR-0.1, SPLIT-0.12)
    fence = box(12.5, 1.65, hi-lo, PWR, 30.35, lo)
    return fence.cut(through_y(PWR, 29, SPLIT, 2.60, 3)).clean()


def drill_shell(s):
    # Both halves print with the mating edge upwards. The hole is open at
    # the parting line and the end of the cable never has to pass through it.
    cable = through_y(PWR, 38.1, SPLIT, 2.60, 4)
    bell = cq.Solid.makeCone(2.60, 3.5, 0.9, (PWR, 40.25, SPLIT), (0, 1, 0))
    tools = [cable.fuse(bell)]
    for side in (-1, 1):
        # Notches only enter the outer edge. Use a guitar pick at the seam.
        tools.append(box(1.8, 11, 1.6, side*45.65, 0, SPLIT-0.8))
    return remove(s, tools)


def base(ease, gap):
    outside = (rounded(0, 0, SPLIT).edges("<Z").chamfer(1.45)
               .edges(">Z").chamfer(0.45).val())
    body = drill_shell(outside.cut(rounded(WALL, FLOOR, SPLIT+1).val()))
    tools = [intake(j*SLOT_PITCH, -39.75) for j in range(-7, 8)]
    tools += [intake(j*SLOT_PITCH, 39.75) for j in range(-2, 8)]
    parts = [throat(False), *jaws(gap)]
    for side in (-1, 1):
        parts.extend(post(side*29, PCB_Y+dy) for dy in (-11.5, 11.5))
        parts.extend(flip_x(edge_clip(y, ease), side) for y in CLIP_Y)
        parts.extend(flip_x(latch(y, ease), side) for y in (-18, 18))
    return unite(remove(body, tools), parts)


def cap(*, side_ticks=0, depth_ticks=0):
    """Each tick removes 0.10 mm of total play, split across opposite faces."""
    if side_ticks not in (0, 1, 2) or depth_ticks not in (0, 1, 2):
        raise ValueError("Use 0 to 2 ticks per axis")
    ix = 2.72 - 0.05*side_ticks
    iy = 2.72 - 0.05*depth_ticks
    outside = (rounded(0, SPLIT, H).edges(">Z").chamfer(1.65)
               .edges("<Z").chamfer(0.45).val())
    body = drill_shell(outside.cut(rounded(WALL, SPLIT-1, DECK).val()))
    # Only the lip grows. Keep its inner face, catch sockets and cable path.
    # Match the tighter corner clearance, with a tangent arc at each flat.
    lip = (roundbox(W-2*ix, D-2*iy, R-max(ix, iy), SPLIT-1.8, DECK+0.2)
           .edges("<Z").chamfer(0.55).val()
           .cut(rounded(4.12, SPLIT-2.0, DECK+0.5).val()))
    cuts = [box(21, 10, 12, PWR, 38, 10)]
    keys = []
    for side in (-1, 1):
        for y in (-18, 18):
            cuts.append(box(9, 9, 12, side*42, y, 10))
            keys.append(flip_x(keyway(y), side))
    body = unite(body, [remove(lip, cuts), throat(True)])
    return remove(body, [*keys, *vents()])


def coupon(tray, cover, path):
    """A slice of the production shells for checking cable fit only."""
    section = box(18, 16, H+2, PWR, 35, -1)
    lo = tray.intersect(section).translate((-PWR-11, -34, 0))
    hi = plate(cover.intersect(section), "Lid").translate((-PWR+11, 34, 0))
    pair = cq.Compound.makeCompound([lo, hi])
    if len(pair.Solids()) != 2:
        raise ValueError("Test piece must contain two halves")
    export(pair, "Cable-fit-test", path, False)


def check_fit(base, lid, gap):
    # Conservative envelopes, not redistributed component CAD. The extreme
    # board thickness is used for the top clearance check. No GPIO header.
    board = roundbox(65, 30, 3, PCB_Z, PCB_Z+1.65).val().translate((0, PCB_Y, 0))
    board = remove(board, [cyl(1.35, 4, x, y, 9) for x in (-29, 29)
                           for y in (-27.5, -4.5)])
    zones = {
        "PCB": board,
        # The mounting holes remain through holes above the board as well.
        "Components": remove(box(56, 23, 4.4, 0, PCB_Y, 11.65),
                             [cyl(1.35, 9, x, y, 9) for x in (-29, 29)
                              for y in (-27.5, -4.5)]),
        "SD": box(17, 13, 3.3, 28.5, -17.9, 11.65),
        "Camera": box(6, 17, 3, -30.0, -16, 11.65),
        "HDMI": box(13, 9, 4, 20.1, -4, 11.65),
        "OTG": box(8.5, 7.5, 3.5, -8.9, -3.5, 11.65),
        "PWR": box(8.5, 7.5, 3.5, PWR, -3.5, 11.65),
        "Plug": box(14, 30, 10, PWR, 14, 8),
        "Cord before grip": through_y(PWR, 29, 13, 2.2, 3.05),
        "Cord after grip": through_y(PWR, 37.75, 13, 2.2, 15),
    }
    static = {"Base": base, "Lid": lid}
    for i, (name, s) in enumerate(static.items()):
        for label, part in list(static.items())[i+1:] + list(zones.items()):
            volume = s.intersect(part).Volume()
            if volume > 1e-5:
                raise ValueError(f"Collision {name}/{label}: {volume:.5f} mm³")
    # Nominal rest interference is intentional. Check both leaves have
    # enough room for outward travel without striking the closed lid.
    for side, leaf in zip((-1, 1), jaws(gap)):
        for d in [2.4, 3.2, 4.0, 4.4]:
            away = max(0, (d-gap)/2)
            if leaf.translate((side*away*1.6, 0, 0)).intersect(lid).Volume() > 1e-5:
                raise ValueError("No space for cable jaw")
    print("No static overlap in shells and hardware envelopes.")


def plate(s, name):
    if name.startswith("Lid"):
        return s.rotate((0, 0, 0), (1, 0, 0), 180).translate((0, 0, H))
    return s


def export(shape, name, path, single=True):
    s = plate(shape, name)
    if not s.isValid() or (single and len(s.Solids()) != 1):
        raise ValueError(f"Invalid CAD solid: {name}")
    dest = path / (name + ".stl")
    s.exportStl(str(dest), tolerance=0.018, angularTolerance=0.10, relative=False)
    mesh = trimesh.load_mesh(dest)
    if not mesh.is_volume or abs(mesh.bounds[0, 2]) > 1e-4:
        raise ValueError(f"Invalid mesh or print pose: {name}")
    if abs(mesh.volume-s.Volume()) > 0.003*s.Volume():
        raise ValueError(f"Mesh volume mismatch: {name}")
    print(f"{name:17} {len(mesh.faces):6} triangles   {s.Volume():8.1f} mm³")


def build(path, gap, ease):
    if not -0.1 <= ease <= 0.20 or not 1.8 <= gap <= 2.8:
        raise ValueError("Use ease -0.10 to +0.20 and a 1.8 to 2.8 mm jaw gap")
    path.mkdir(parents=True, exist_ok=True)
    assembly = cq.Assembly(name="Foothold")
    colors = {"black": (0.016, 0.018, 0.02), "emerald": (0.0, 0.35, 0.158),
              "lime": (0.70, 0.80, 0.033), "white": (0.95, 0.93, 0.88)}
    def add(shape, name, color):
        assembly.add(shape, name=name, color=cq.Color(*colors[color]))

    artwork = {**underside(), **logo()}
    for name, shapes in artwork.items():
        group = cq.Compound.makeCompound(shapes)
        export(group, name, path, False)
        add(group, name, name.split("-")[1])
    # Make shared boundaries from the same exact solids as the inlays.
    def decorated(s, part):
        pieces = [v for name, vs in artwork.items() if name.startswith(part) for v in vs]
        shell = remove(s, pieces)
        if abs(shell.Volume()+sum(v.Volume() for v in pieces)-s.Volume()) > 0.001:
            raise ValueError(f"Overlapping or unseated inlay on {part}")
        export(shell, part, path)
        add(shell, part, "emerald")
        return shell
    raw_tray, raw_cap = base(ease, gap), cap()
    coupon(raw_tray, raw_cap, path)
    tray = decorated(raw_tray, "Base")
    cover = decorated(raw_cap, "Lid")
    check_fit(tray, cover, gap)
    assembly.export(str(path / "Foothold.step"))
    imported = cq.importers.importStep(str(path / "Foothold.step")).val()
    count = 2+sum(map(len, artwork.values()))
    if not imported.isValid() or len(imported.Solids()) != count:
        raise ValueError("STEP round trip failed")
    print(f"STEP validated, {count} solids across two shells including color regions.")


if __name__ == "__main__":
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("--out", type=Path, default=Path(__file__).parent / "silk-v2/models")
    p.add_argument("--gap", type=float, default=2.05, help="Unloaded width between jaws in mm")
    p.add_argument("--ease", type=float, default=0, help="Reduce snap projection in mm")
    args = p.parse_args()
    build(args.out, args.gap, args.ease)
