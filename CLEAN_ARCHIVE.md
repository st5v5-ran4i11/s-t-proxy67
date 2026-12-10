# Clean archive

Удалены только файлы/папки, которые не используются текущим исходным проектом:

- старые собранные `Skibidi_toilet_VPN.exe` и `Start.exe`;
- старый launcher `Skib.evb`;
- старые GUI/launcher scripts: `monitor_gui.ps1`, `settings_gui.ps1`, `start_server_hidden.vbs`;
- legacy terminal progress `internal/progress/terminal.go`;
- неиспользуемые модели `Server`, `FetchResult`, `Source`;
- legacy icons, принадлежавшие старому launcher;
- пустой `.gitkeep` из `data/history`.

Сохранены:
- исходный Go-код;
- Core/Engine/Event Bus/Pipeline;
- GUI;
- LxBox runtime (`tools/sing-box-lx`);
- конфигурации;
- история ALL/STABLE;
- текущие subscriptions;
- используемый `share_server.ps1`;
- changelog.

Это cleanup архива, а не изменение логики программы.
