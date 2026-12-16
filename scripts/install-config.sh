#!/bin/sh
set -eu

config_dir=${OFILES_CONFIG_DIR:-}
if [ "$#" -gt 0 ]; then
	if [ "$#" -ne 2 ] || [ "$1" != "--config-dir" ]; then
		printf 'Usage: %s [--config-dir PATH]\n' "$0" >&2
		exit 2
	fi
	config_dir=$2
fi

if [ -z "$config_dir" ]; then
	case "$(uname -s 2>/dev/null || printf unknown)" in
		Darwin) config_dir=${HOME:?HOME is not set}/Library/Application\ Support/ofiles ;;
		*) config_dir=${XDG_CONFIG_HOME:-${HOME:?HOME is not set}/.config}/ofiles ;;
	esac
fi

script_dir=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
source_dir=$(CDPATH= cd -- "$script_dir/../config" && pwd)
mkdir -p "$config_dir/themes" "$config_dir/profiles"

installed=0
copy_if_missing() {
	source=$1
	destination=$2
	if [ ! -e "$destination" ] && [ ! -L "$destination" ]; then
		cp -p "$source" "$destination"
		installed=$((installed + 1))
	fi
}

copy_if_missing "$source_dir/init.lua" "$config_dir/init.lua"
for theme in "$source_dir"/themes/*.lua; do
	[ -f "$theme" ] || continue
	copy_if_missing "$theme" "$config_dir/themes/$(basename "$theme")"
done
for profile in "$source_dir"/profiles/*.lua; do
	[ -f "$profile" ] || continue
	copy_if_missing "$profile" "$config_dir/profiles/$(basename "$profile")"
done

printf 'Seeded %s missing OFiles Lua config file(s) in %s. Existing files were preserved.\n' "$installed" "$config_dir"
