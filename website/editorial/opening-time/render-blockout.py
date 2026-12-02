#!/usr/bin/env python3
"""Deterministic empty geometry review, not a photographic master or provider render."""
import json
import math
from pathlib import Path

ROOT = Path(__file__).resolve().parent
scene = json.loads((ROOT / 'scene.json').read_text())
cam = scene['camera']['master']
eye = cam['position']
W, H = 1200, 800

def sub(a, b): return tuple(x-y for x, y in zip(a,b))
def dot(a, b): return sum(x*y for x,y in zip(a,b))
def unit(a): return tuple(x/math.sqrt(dot(a,a)) for x in a)
def cross(a, b): return (a[1]*b[2]-a[2]*b[1], a[2]*b[0]-a[0]*b[2], a[0]*b[1]-a[1]*b[0])
fwd = unit(sub(cam['look_at'], eye)); right = unit(cross(fwd, (0,0,1))); up = cross(right, fwd)

def camera(p):
    d=sub(p,eye); return dot(d,right), dot(d,up), dot(d,fwd)

def clip(points):
    """Clip to a small near plane before perspective division."""
    result=[]
    for a,b in zip(points,points[1:]+points[:1]):
        ai,bi=a[2]>=.08,b[2]>=.08
        if ai: result.append(a)
        if ai!=bi:
            t=(.08-a[2])/(b[2]-a[2]);result.append(tuple(x+(y-x)*t for x,y in zip(a,b)))
    return result

def project(p):
    x,y,z=p; f=cam['lens_mm_full_frame']; return W/2+x/z*f/36*W,H/2-y/z*f/24*H

def poly(points, color, stroke='none', width=1):
    coords=clip([camera(p) for p in points])
    if len(coords)<3: return ''
    vertices=' '.join(f'{x:.2f},{y:.2f}' for x,y in map(project,coords))
    return f'<polygon points="{vertices}" fill="{color}" stroke="{stroke}" stroke-width="{width}"/>'

def square(z,x,y,w,d): return [(x,y,z),(x+w,y,z),(x+w,y+d,z),(x,y+d,z)]

def eps(p):
    x,y,z=camera(p); return x/z*cam['lens_mm_full_frame']/18,y/z*cam['lens_mm_full_frame']/12

# Geometry-only test: fixed openings and counter fit the named master. It does not prove rendered-world continuity.
for name,point in [('W1 sill near',(6.8,.75,.62)),('W1 head near',(6.8,.75,2.83)),('W2 head far',(6.8,4.68,2.83)),('C1 far northwest',(2.7,5.43,1.05))]:
    u,v=eps(point)
    assert abs(u)<1 and abs(v)<1, (name,u,v)

out=['''<svg xmlns="http://www.w3.org/2000/svg" width="1200" height="890" viewBox="0 0 1200 890" role="img" aria-labelledby="title desc"><title id="title">Opening hour A01 camera blockout</title><desc id="desc">A perspective geometry study of the proposed empty cafe from the exact A01 camera; no people, no photographic master.</desc><defs><linearGradient id="wall" x2=".9" y2=".4"><stop stop-color="#d8c9ad"/><stop offset="1" stop-color="#a9987e"/></linearGradient><linearGradient id="floor" x2=".5" y2="1"><stop stop-color="#aa8464"/><stop offset="1" stop-color="#d3ad83"/></linearGradient><linearGradient id="glass" x2="0" y2="1"><stop stop-color="#e9dcc7"/><stop offset=".4" stop-color="#b6b4a5"/><stop offset="1" stop-color="#9b8c78"/></linearGradient><clipPath id="frame"><rect width="1200" height="800"/></clipPath></defs><rect width="1200" height="890" fill="#28231e"/><g clip-path="url(#frame)">''']
# Room envelope in view, without any invented additional visible geography.
out += [poly(square(0,0,0,6.8,5.7),'url(#floor)'),poly([(0,5.7,0),(6.8,5.7,0),(6.8,5.7,3.15),(0,5.7,3.15)],'url(#wall)'),poly([(6.8,0,0),(6.8,5.7,0),(6.8,5.7,3.15),(6.8,0,3.15)],'#c6b698'),poly([(0,0,3.15),(6.8,0,3.15),(6.8,5.7,3.15),(0,5.7,3.15)],'#aa9981')]
# Window geometry is fixed to east. Sky/pavement are swatches, not photography.
for a,b in [(.75,2.45),(2.85,4.68)]:
    ymid=(a+b)/2
    def pane(lo,hi,zlo,zhi,fill,stroke='none',width=1):
        return poly([(6.79,lo,zlo),(6.79,hi,zlo),(6.79,hi,zhi),(6.79,lo,zhi)],fill,stroke,width)
    out.append(pane(a,b,.62,2.83,'url(#glass)','#3b342c',7))
    out.append(pane(a+.035,b-.035,.66,1.05,'#a49885'))
    out.append(pane(ymid-.015,ymid+.015,.62,2.83,'#332f2a'))
    out.append(pane(a,b,1.95,1.98,'#332f2a'))
# Opening daylight study (illustrative swatches only; shadows remain pending actual imagery).
for a,b in [(.75,2.45),(2.85,4.68)]:
    lo,hi=.62,2.83; az=math.radians(110); el=math.radians(18)
    travel=lambda z: min(5.8,z/math.tan(el))
    def drop(y,z):
        l=travel(z); return (6.8-math.sin(az)*l,min(5.7,y-math.cos(az)*l),.008)
    out.append(poly([drop(a,lo),drop(b,lo),drop(b,hi),drop(a,hi)],'#f0cb8d77'))

# Box-shaped objects use exact planned footprints. Render only visible front faces, back-to-front.
objects=[]
def box(x,y,z,w,d,h,top,front,side):
    p=[(x,y,z),(x+w,y,z),(x+w,y+d,z),(x,y+d,z),(x,y,z+h),(x+w,y,z+h),(x+w,y+d,z+h),(x,y+d,z+h)]
    faces=[((0,1,5,4),(0,-1,0),front),((1,2,6,5),(1,0,0),side),((2,3,7,6),(0,1,0),front),((3,0,4,7),(-1,0,0),side),((4,5,6,7),(0,0,1),top)]
    visible=[]
    for indexes,n,color in faces:
        vertices=[p[i] for i in indexes];center=tuple(sum(v[k] for v in vertices)/4 for k in range(3))
        if dot(n,sub(eye,center))>0:visible.append((camera(center)[2],poly(vertices,color,'#36291e',.7)))
    objects.append((camera((x+w/2,y+d/2,z+h/2))[2],''.join(v for _,v in sorted(visible,reverse=True))))
# Counter C1 and stone top.
box(2.7,4.65,0,3.63,.78,.99,'#5c3d2d','#65432e','#47332a');box(2.7,4.65,.99,3.63,.78,.06,'#e3d3b7','#c0aa8c','#aa967d')
# Banquette and backrest.
box(.17,2.13,0,.63,2.24,.47,'#a05e40','#744d38','#966044');box(.17,2.13,.47,.14,2.24,.5,'#9a5b3d','#88543c','#6b412f')
# Table tops and pedestal legs, chair blocks; exact centers in record.
for landmark in scene['fixed_landmarks']:
    if landmark['id'] in ['T1','T2','T3','T4']:
        x,y,_=landmark['center'];box(x-.06,y-.06,0,.12,.12,.72,'#3b342b','#42372d','#302a23');box(x-.34,y-.34,.72,.68,.68,.035,'#ac7951','#82583c','#714b34')
chairs=next(l for l in scene['fixed_landmarks'] if l['id']=='CHAIRS')
for x,y in chairs['centers_xy']:
    for dx,dy in [(-.17,-.17),(.14,-.17),(-.17,.14),(.14,.14)]:box(x+dx,y+dy,0,.035,.035,.43,'#5c4030','#513b2a','#402e22')
    box(x-.215,y-.215,.43,.43,.43,.045,'#8b5e40','#5f422f','#6d4c34')
    dx=.16 if x in (5.89,1.89) else -.20
    box(x+dx,y-.215,.475,.045,.43,.42,'#8b5e40','#714b34','#573a2b')
out.extend(v for _,v in sorted(objects,reverse=True))
# Pendant ellipses sized by projection; not detailed light simulation.
for x,y,z in next(l for l in scene['fixed_landmarks'] if l['id']=='L1')['centers']:
    s,t=project(camera((x,y,z))); sx,sy=project(camera((x,y,3.15))); rad=cam['lens_mm_full_frame']/36*W*.14/camera((x,y,z))[2]
    out.append(f'<path d="M{sx:.1f} {sy:.1f}L{s:.1f} {t:.1f}" stroke="#42382e" stroke-width="2"/><ellipse cx="{s:.1f}" cy="{t:.1f}" rx="{rad:.1f}" ry="{rad:.1f}" fill="#f9e7bd" stroke="#bda789" stroke-width="1.5"/>')
out.append('''</g><g font-family="Arial,sans-serif" fill="#f2e3cb"><text x="25" y="836" font-size="25">Opening hour — A01 / 28mm</text><text x="27" y="864" font-size="13" letter-spacing="1.4">EMPTY PERSPECTIVE BLOCKOUT · EXACT PROPOSED CAMERA · MATERIAL/SUN SWATCHES · NOT A PHOTOGRAPH</text></g></svg>''')
(ROOT/'camera-a01.svg').write_text(''.join(out)+'\n')
print('A01 projected fixed anchors in frame; SVG generated without media provider.')
