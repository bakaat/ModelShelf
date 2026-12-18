Model Shelf - Pakiet zasobow graficznych (Opcja 1: Emblem / Hexagon)
====================================================================

PALETA KOLOROW:
- Ciemne tlo (Dark Navy):       #091117 / #13232E
- Bialy tekst ("Model"):        #F4F7FA (na jasne tlo: #0C1924)
- Niebieski/Cyjan ("Shelf"):    #72DCF3 (na jasne tlo: #149CC0)
- Gradient sygnetu (ciemne):    #9AEFFF -> #68D9F3 -> #3BAAD0
- Gradient sygnetu (jasne):     #22B8DC -> #1394B8 -> #0B6E8C

STRUKTURA PLIKOW:
1. /svg/ (Wektory - bezstratne skalowanie)
   - modelshelf-icon.svg                 : Sam sygnet (przezroczyste tlo)
   - modelshelf-icon-dark-bg.svg         : Ikona na ciemnym zaokraglonym kwadracie
   - modelshelf-logo-horizontal-dark.svg : Logo poziome na ciemne tlo (np. naglowek strony)
   - modelshelf-logo-horizontal-light.svg: Logo poziome na jasne tlo
   - modelshelf-logo-vertical-dark.svg   : Logo pionowe na ciemne tlo
   - modelshelf-logo-vertical-light.svg  : Logo pionowe na jasne tlo

2. /web/ (PNG + WebP gotowe na strone WWW)
   - logo-horizontal-dark / light (.png, .webp) : 1840x520 px
   - logo-vertical-dark / light (.png, .webp)   : 1024x960 px
   - icon-transparent-512 (.png, .webp)         : 512x512 px
   - og-image-1200x630.png                      : Grafika Open Graph / Social Media

3. /favicon/ (Ikony do przegladarki)
   - favicon.ico           : Wielorozdzielcza ikona (16x16, 32x32, 48x48)
   - favicon.svg           : Nowoczesna favikona wektorowa
   - favicon-16x16.png     : PNG 16x16
   - favicon-32x32.png     : PNG 32x32
   - apple-touch-icon.png  : Ikona Safari / iOS (180x180)

4. /app-icons/ (Ikony aplikacji mobilnych, PWA i desktop)
   - ios-app-icon-1024x1024.png      : App Store (pelne tlo bez przezroczystosci)
   - android-chrome-192x192.png      : Android / PWA
   - android-chrome-512x512.png      : Android / PWA
   - maskable-icon-512x512.png       : Ikona adaptacyjna Android / PWA (safe-zone)
   - app-icon-rounded-512x512.png    : Zaokraglona ikona (macOS / prezentacje)
   - app-icon-rounded-1024x1024.png  : Zaokraglona ikona 1024px
   - site.webmanifest                : Gotowy manifest PWA
   - head-snippet.html               : Gotowe tagi HTML do wklejenia w <head>
