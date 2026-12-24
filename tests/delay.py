# Relais qui ajoute une latence, comme un vrai réseau : port 2023 -> 2022
import asyncio,sys
D=float(sys.argv[1])
async def pipe(r,w):
  q=asyncio.Queue();L=asyncio.get_event_loop()
  async def out():
    while 1:
      t,d=await q.get()
      if d is None: w.close();return
      s=t-L.time()
      if s>0: await asyncio.sleep(s)
      w.write(d);await w.drain()
  asyncio.create_task(out())
  try:
    while d:=await r.read(65536): q.put_nowait((L.time()+D,d))
  except Exception: pass
  q.put_nowait((0,None))
async def h(r,w):
  a,b=await asyncio.open_connection('127.0.0.1',2022);asyncio.create_task(pipe(r,b));asyncio.create_task(pipe(a,w))
async def main():
  s=await asyncio.start_server(h,'127.0.0.1',2023);await s.serve_forever()
asyncio.run(main())
