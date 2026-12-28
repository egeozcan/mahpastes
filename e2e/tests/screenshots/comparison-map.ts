// Render both editions of the same fictional map in the screenshot browser.
// The new branch and rerouted airport line leave most of the canvas unchanged.
export function comparisonMap(updated: boolean): string {
  const canvas = document.createElement('canvas');
  canvas.width = 1000;
  canvas.height = 520;
  const ctx = canvas.getContext('2d')!;
  ctx.fillStyle = '#efece5';
  ctx.fillRect(0, 0, canvas.width, canvas.height);
  ctx.lineJoin = ctx.lineCap = 'round';

  function line(color: string, width: number, path: string) {
    ctx.strokeStyle = color;
    ctx.lineWidth = width;
    ctx.stroke(new Path2D(path));
  }

  function label(x: number, y: number, text: string, size = 14, color = '#222c3a', weight = 600, align: CanvasTextAlign = 'left') {
    ctx.textAlign = align;
    ctx.font = `${weight} ${size}px Arial, sans-serif`;
    ctx.fillStyle = color;
    ctx.fillText(text, x, y);
  }

  function station(x: number, y: number, name: string, dx: number, dy: number, radius = 7) {
    ctx.beginPath();
    ctx.arc(x, y, radius, 0, 2 * Math.PI);
    ctx.fillStyle = '#fffef9';
    ctx.fill();
    ctx.strokeStyle = '#293442';
    ctx.lineWidth = 3.5;
    ctx.stroke();
    label(x + dx, y + dy, name);
  }

  const red = '#e45534', green = '#008b76', blue = '#2761bd', ink = '#192e3c';
  line('#d1e4e6', 48, 'M710 -30L630 50L630 225Q630 280 575 280L250 280Q160 280 160 370L160 560');
  for (let x = 0; x < canvas.width; x += 56) line('#ffffff88', 1, `M${x} 0v520`);
  for (let y = 0; y < canvas.height; y += 56) line('#ffffff88', 1, `M0 ${y}h1000`);
  label(50, 56, 'Westhaven', 37, ink, 800);
  label(51, 80, 'CITY RAIL     /     NETWORK MAP', 13, '#46585d');
  label(950, 50, updated ? 'EDITION  02' : 'EDITION  01', 14, ink, 600, 'right');

  line(green, 12, 'M82 187H344Q374 187 374 217V346Q374 368 396 368H914');
  line(blue, 12, 'M229 437L461 205Q479 187 505 187H913');
  if (updated) {
    line(green, 12, 'M82 187V268Q82 280 92 290L180 378H245');
    line(red, 12, 'M254 111H452Q484 111 507 134L724 351Q740 368 758 368H786');
    station(82, 249, 'Docklands', 15, 5);
    station(130, 328, 'Quayside', -90, 3);
    station(245, 378, 'Stone St', -37, -19);
    station(694, 321, 'Meadow', 17, -5);
    station(786, 368, 'Airport', -22, 30, 11);
  } else {
    line(red, 12, 'M254 111H452Q484 111 507 134L754 381Q777 404 810 404H914');
    station(783, 399, 'Depot', -35, 32);
    station(914, 404, 'Airport', -21, 28);
  }

  station(82, 187, 'West Pier', -27, -18);
  station(212, 187, 'Oak St', -20, -18);
  station(315, 187, 'Museum', -25, -18);
  station(374, 241, 'Civic Hall', -82, 4);
  station(374, 292, 'Union', -60, 4, 11);
  station(458, 368, 'Library', -23, 27);
  station(605, 368, 'Arcade', -27, 27);
  station(914, 368, 'East Gate', -32, -19);
  station(229, 437, 'Harbour', -68, -5);
  station(309, 357, 'Pine', -45, -7);
  station(466, 201, 'Old Town', -54, -20);
  station(560, 187, 'Central', -26, 32, 11);
  station(699, 187, 'Market', -23, -18);
  station(802, 187, 'Hill Park', -26, -18);
  station(913, 187, 'Gardens', -27, -18);
  station(254, 111, 'Cove', -16, 28);
  station(380, 111, 'Stadium', -26, 28);
  station(649, 276, 'River St', 19, -6);
  ['Park Line', 'Harbour Line', 'Airport Line'].forEach((name, i) => {
    const x = 470 + i * 166;
    line([green, blue, red][i], 8, `M${x} 474h23`);
    label(x + 35, 479, name, 14, ink);
  });
  return canvas.toDataURL('image/png').split(',')[1];
}
