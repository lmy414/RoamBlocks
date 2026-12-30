// 本插件声明的全部名字（docs/names.md）：`dev.roamblocks.isolated-archive.<short>`。
import { plugin } from "@earendil-works/pi-roam/v1";
export const archivePlugin = plugin("dev.roamblocks.isolated-archive");
/** 本机 `pi-roam` 经数据目录官方通道（`server.sock`）调用的命令名。 */
export const ARCHIVE_COMMAND = "isolated-archive";
