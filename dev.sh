#!/bin/bash
 
SERVER_PORT=8080
PROXY_PORT=7331
 
echo "Iniciando modo dev en http://localhost:$PROXY_PORT"

# El navegador lo abre este script y no templ (--open-browser): templ solo lo abre cuando la
# página responde en menos de 1 s, y con Neon en frío la primera tarda más, así que podía no
# abrirse nunca. Aquí se espera a que el proxy deje de dar error, sin límite por petición.
(
  until curl -sf -o /dev/null --max-time 30 "http://localhost:$PROXY_PORT/"; do
    sleep 1
  done
  xdg-open "http://localhost:$PROXY_PORT" >/dev/null 2>&1
) &
OPENER=$!
# Si templ termina (Ctrl+C o un error) antes de que cargue la página, la espera se cancela.
trap 'kill $OPENER 2>/dev/null' EXIT
 
templ generate --watch \
  --proxy="http://localhost:$SERVER_PORT" \
  --proxyport=$PROXY_PORT \
  --open-browser=false \
  --watch-pattern="(.+\.go$)|(.+\.templ$)|(.+\.css$)|(.+\.js$)" \
  --cmd="go run cmd/server/main.go"
 