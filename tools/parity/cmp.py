import json,re,sys
og=json.load(open('og.json'))
ex={}
for line in open('excel_vals.tsv',encoding='utf8'):
    line=line.rstrip('\n')
    if not line: continue
    k,_,v=line.partition('\t'); ex[k]=v
def norm(s):
    s=s.strip().replace(' ',' ')
    return s
def num(s):
    t=norm(s).replace(' ','')
    t=re.sub(r'(?<=\d),(?=\d)', '.', t) if re.fullmatch(r'-?\d+,\d+(E[+-]?\d+)?',t) else t
    try: return float(t)
    except: return None
diff=[];ok=0
for k in sorted(og,key=int):
    f,v=og[k]; e=ex.get(k,'<missing>')
    a,b=num(v),num(e)
    same = (a is not None and b is not None and (abs(a-b)<=1e-9*max(1,abs(a),abs(b)))) or norm(v)==norm(e)
    if same: ok+=1
    else: diff.append((f,v,e))
print(ok,len(og),len(diff))
for f,v,e in diff: print(f"{f}\n   OG:{v!r}\n   XL:{e!r}")
