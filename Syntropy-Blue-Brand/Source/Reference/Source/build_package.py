def pdf_path(c, data):
    tokens = re.findall('[MLCZ]|[-+]?(?:\\d*\\.\\d+|\\d+)', data)
    p = c.beginPath()
    i = 0
    while i < len(tokens):
        command = tokens[i]
        i += 1
        if command == 'Z':
            p.close()
        else:
            n = 6 if command == 'C' else 2
            v = [float(x) for x in tokens[i:i + n]]
            i += n
            if command == 'M':
                p.moveTo(*v)
            elif command == 'L':
                p.lineTo(*v)
            else:
                p.curveTo(*v)
    return p

def bbox(data):
    from fontTools.pens.boundsPen import BoundsPen
    from fontTools.svgLib.path import parse_path
    p = BoundsPen(None)
    parse_path(data, p)
    return p.bounds

def draw_logo(c, file, x, y, width):
    r = ET.parse(file).getroot()
    vx, vy, vw, vh = map(float, r.get('viewBox').split())
    s = width / vw
    c.saveState()
    c.translate(x, y + vh * s)
    c.scale(s, -s)
    c.translate(-vx, -vy)
    defs = {e.get('id'): e for e in r.iter() if e.get('id')}

    def draw(e):
        if e.tag == tag('g'):
            c.saveState()
            if e.get('clip-path'):
                clip = defs[e.get('clip-path')[5:-1]][0]
                c.clipPath(pdf_path(c, clip.get('d')), stroke=0, fill=0, fillMode=0)
            for child in e:
                draw(child)
            c.restoreState()
        elif e.tag == tag('path'):
            data = e.get('d')
            p = pdf_path(c, data)
            fill = e.get('fill', '#000000')
            mode = 0 if e.get('fill-rule') == 'evenodd' else 1
            if fill.startswith('url('):
                gradient = defs[fill[5:-1]]
                loX, loY, hiX, hiY = bbox(data)
                if gradient.get('gradientUnits') == 'userSpaceOnUse':
                    coords = [float(gradient.get(k, '0')) for k in ['x1', 'y1', 'x2', 'y2']]
                else:
                    coords = [loX + float(gradient.get('x1', '0')) * (hiX - loX), loY + float(gradient.get('y1', '0')) * (hiY - loY), loX + float(gradient.get('x2', '1')) * (hiX - loX), loY + float(gradient.get('y2', '0')) * (hiY - loY)]
                c.saveState()
                c.clipPath(p, stroke=0, fill=0, fillMode=mode)
                c.linearGradient(*coords, [HexColor(stop.get('stop-color')) for stop in gradient], positions=[float(stop.get('offset', '0')) for stop in gradient], extend=True)
                c.restoreState()
            else:
                c.setFillColor(HexColor(fill))
                c.drawPath(p, stroke=0, fill=1, fillMode=mode)
    for e in r:
        if e.tag != tag('defs'):
            draw(e)
    c.restoreState()