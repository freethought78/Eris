import sys,re
b=open(sys.argv[1],'rb').read()
# access units by first_mb==0 slices
pos=[m.start() for m in re.finditer(b'\x00\x00\x01',b)]+[len(b)]
fr=[];cur=None
pend=0
for i in range(len(pos)-1):
    h=b[pos[i]+3]; t=h&31; ref=(h>>5)&3; n=pos[i+1]-pos[i]
    if t in(1,5):
        first=b[pos[i]+4]&0x80
        if first: cur=[n+pend,ref,t]; fr.append(cur); pend=0
        else: cur[0]+=n
    else: pend+=n
R=[f[0] for f in fr if f[1]]; N=[f[0] for f in fr if not f[1]]
sz=sorted(f[0] for f in fr[5:])
print(f"{len(fr)} frames, skippable {len(N)} ({100*len(N)/len(fr):.0f}%), their share of the data {100*sum(N)/(sum(N)+sum(R)):.0f}%; frame KB: middle {sz[len(sz)//2]/1000:.1f}, 99% {sz[int(.99*len(sz))]/1000:.1f}, biggest {sz[-1]/1000:.1f}; pattern {''.join('R' if f[1] else '-' for f in fr[:24])}")
if len(sys.argv)>2: # write without the skippable ones
    out=bytearray()
    for i in range(len(pos)-1):
        h=b[pos[i]+3]
        if (h&31)==1 and not (h>>5)&3: continue
        s=pos[i]; out+=b[s:pos[i+1]]
    open(sys.argv[2],'wb').write(out)
