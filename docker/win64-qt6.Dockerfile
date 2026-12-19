# Windows (mingw64 + Qt6) çapraz derleme imajı — GitHub Actions ubuntu runner'da kullanılır.
FROM fedora:41

RUN dnf -y --setopt=install_weak_deps=False install \
    mingw64-qt6-qtbase.x86_64 \
    mingw64-gcc.x86_64 \
    mingw64-gcc-c++.x86_64 \
    golang.x86_64 \
    zip unzip && dnf clean all

ENV CC=x86_64-w64-mingw32-gcc \
    CXX=x86_64-w64-mingw32-g++ \
    GOOS=windows \
    CGO_ENABLED=1 \
    GOTOOLCHAIN=auto \
    GOSUMDB=sum.golang.org \
    PKG_CONFIG_PATH=/usr/x86_64-w64-mingw32/sys-root/mingw/lib/pkgconfig/
