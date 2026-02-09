#!/usr/bin/env python3
# -*- coding: utf-8 -*-

"""
内网穿透工具 (基于FRP)
主程序入口文件

Author: pengcunfu
Date: 2025-12-02
Version: 1.0.0
"""

import sys
import os
from PySide6.QtWidgets import QApplication
from PySide6.QtGui import QIcon

# 添加app目录到Python路径
app_dir = os.path.join(os.path.dirname(os.path.abspath(__file__)), 'app')
sys.path.insert(0, app_dir)

from main_window import MainWindow

def main():
    """主函数"""
    # 创建应用程序
    app = QApplication(sys.argv)

    # 设置应用程序信息
    app.setApplicationName("内网穿透工具")
    app.setApplicationVersion("1.0.0")
    app.setOrganizationName("NetworkPenetrationTools")

    # 设置高DPI支持 (Qt6中已默认启用)
    # app.setAttribute(Qt.AA_EnableHighDpiScaling, True)  # 已弃用
    # app.setAttribute(Qt.AA_UseHighDpiPixmaps, True)      # 已弃用

    # 设置样式
    app.setStyle("windowsvista")

    # 设置应用程序图标 (如果有的话)
    try:
        icon_path = os.path.join(os.path.dirname(os.path.abspath(__file__)), "icon.png")
        if os.path.exists(icon_path):
            app.setWindowIcon(QIcon(icon_path))
    except Exception:
        pass

    # 创建主窗口
    try:
        window = MainWindow()
        window.show()

        # 运行应用程序
        sys.exit(app.exec())

    except Exception as e:
        print(f"启动应用程序失败: {str(e)}")
        sys.exit(1)

if __name__ == "__main__":
    main()