#!/bin/sh
# Install only into a free slot and identify our file by its ownership link.
set -eu

case "$#:${1-}" in
    3:install|2:uninstall) ;;
    *)
        printf '%s\n' 'Usage: install.sh install DIRECTORY BINARY or install.sh uninstall DIRECTORY' >&2
        exit 2
        ;;
esac

action=$1
directory=$2
if [ -z "$directory" ]; then
    printf '%s\n' 'Specify a nonempty installation directory.' >&2
    exit 2
fi
target="$directory/zsvirt"
owner="$directory/.zsvirt-cli-go-installed"

owned() {
    [ -f "$target" ] && [ ! -L "$target" ] &&
        [ -f "$owner" ] && [ ! -L "$owner" ] && [ "$target" -ef "$owner" ]
}

case "$action" in
    install)
        source=$3
        install -d "$directory"
        if [ -e "$target" ] || [ -L "$target" ]; then
            if owned && cmp -s "$source" "$target"; then
                exit 0
            fi
            if owned; then
                printf '%s\n' 'zsvirt is already installed here. Uninstall it from this directory before installing a new build.' >&2
            else
                printf '%s\n' 'The install path already has a zsvirt entry. Choose a different install prefix.' >&2
            fi
            exit 1
        fi
        if [ -e "$owner" ] || [ -L "$owner" ]; then
            printf '%s\n' 'The install ownership path is occupied. Choose a different install prefix.' >&2
            exit 1
        fi
        staged=$(mktemp "$directory/.zsvirt-cli-go-install.XXXXXX")
        trap 'unlink "$staged"' EXIT
        install -m 0755 "$source" "$staged"
        ln "$staged" "$owner"
        if ! ln "$staged" "$target"; then
            unlink "$owner"
            exit 1
        fi
        ;;
    uninstall)
        if [ ! -e "$target" ] && [ ! -L "$target" ]; then
            exit 0
        fi
        if ! owned; then
            printf '%s\n' 'The existing zsvirt entry belongs to another installation.' >&2
            exit 1
        fi
        unlink "$target"
        unlink "$owner"
        ;;
esac
