from PySide6.QtWidgets import (QDialog, QVBoxLayout, QHBoxLayout, QFormLayout,
                             QLineEdit, QComboBox, QSpinBox, QLabel, QPushButton,
                             QTextEdit, QCheckBox, QDialogButtonBox, QMessageBox)
from PySide6.QtCore import Qt

class TunnelConfigDialog(QDialog):
    """穿透配置对话框"""

    def __init__(self, parent=None):
        super().__init__(parent)
        self.setWindowTitle("添加穿透规则")
        self.setModal(True)
        self.resize(500, 400)

        self.init_ui()

    def init_ui(self):
        """初始化界面"""
        layout = QVBoxLayout(self)

        # 基本信息表单
        form_layout = QFormLayout()

        # 名称
        self.name_edit = QLineEdit()
        self.name_edit.setPlaceholderText("例如: web_server")
        form_layout.addRow("规则名称:", self.name_edit)

        # 类型
        self.type_combo = QComboBox()
        self.type_combo.addItems(["tcp", "udp", "http", "https", "tcpmux", "stcp", "xtcp"])
        self.type_combo.currentTextChanged.connect(self.on_type_changed)
        form_layout.addRow("穿透类型:", self.type_combo)

        # 本地IP
        self.local_ip_edit = QLineEdit("127.0.0.1")
        form_layout.addRow("本地IP:", self.local_ip_edit)

        # 本地端口
        self.local_port_edit = QSpinBox()
        self.local_port_edit.setRange(1, 65535)
        self.local_port_edit.setValue(22)
        form_layout.addRow("本地端口:", self.local_port_edit)

        # 远程端口 (TCP/UDP)
        self.remote_port_edit = QSpinBox()
        self.remote_port_edit.setRange(1, 65535)
        self.remote_port_edit.setValue(2222)
        form_layout.addRow("远程端口:", self.remote_port_edit)

        # 域名 (HTTP/HTTPS)
        self.domains_edit = QTextEdit()
        self.domains_edit.setMaximumHeight(80)
        self.domains_edit.setPlaceholderText("每行一个域名，例如:\nyourdomain.com\nwww.yourdomain.com")
        form_layout.addRow("自定义域名:", self.domains_edit)

        layout.addLayout(form_layout)

        # 高级选项
        advanced_group = QVBoxLayout()
        advanced_group.addWidget(QLabel("高级选项:"))

        # 子域名
        subdomain_layout = QHBoxLayout()
        self.use_subdomain_checkbox = QCheckBox("使用子域名")
        self.subdomain_edit = QLineEdit()
        self.subdomain_edit.setEnabled(False)
        self.subdomain_edit.setPlaceholderText("例如: myapp")
        self.use_subdomain_checkbox.stateChanged.connect(self.on_subdomain_changed)
        subdomain_layout.addWidget(self.use_subdomain_checkbox)
        subdomain_layout.addWidget(self.subdomain_edit)
        subdomain_layout.addStretch()
        advanced_group.addLayout(subdomain_layout)

        # 加密
        self.use_encryption_checkbox = QCheckBox("启用加密")
        advanced_group.addWidget(self.use_encryption_checkbox)

        # 压缩
        self.use_compression_checkbox = QCheckBox("启用压缩")
        advanced_group.addWidget(self.use_compression_checkbox)

        layout.addLayout(advanced_group)

        # 按钮
        button_box = QDialogButtonBox(QDialogButtonBox.Ok | QDialogButtonBox.Cancel)
        button_box.accepted.connect(self.accept)
        button_box.rejected.connect(self.reject)
        layout.addWidget(button_box)

        # 初始状态
        self.on_type_changed(self.type_combo.currentText())

    def on_type_changed(self, tunnel_type: str):
        """类型改变时更新界面"""
        is_tcp_udp = tunnel_type in ['tcp', 'udp']
        is_http_https = tunnel_type in ['http', 'https']

        self.remote_port_edit.setEnabled(is_tcp_udp)
        self.domains_edit.setEnabled(is_http_https)
        self.use_subdomain_checkbox.setEnabled(is_http_https)

    def on_subdomain_changed(self, state: int):
        """子域名选项改变时"""
        use_subdomain = (state == Qt.Checked)
        self.subdomain_edit.setEnabled(use_subdomain)

    def get_tunnel_config(self) -> dict:
        """获取穿透配置"""
        tunnel_type = self.type_combo.currentText()

        config = {
            "name": self.name_edit.text(),
            "type": tunnel_type,
            "local_ip": self.local_ip_edit.text(),
            "local_port": self.local_port_edit.value(),
            "use_encryption": self.use_encryption_checkbox.isChecked(),
            "use_compression": self.use_compression_checkbox.isChecked()
        }

        # 根据类型添加特定配置
        if tunnel_type in ['tcp', 'udp']:
            config["remote_port"] = self.remote_port_edit.value()
        elif tunnel_type in ['http', 'https']:
            # 处理域名
            domains_text = self.domains_edit.toPlainText().strip()
            if domains_text:
                config["custom_domains"] = [domain.strip() for domain in domains_text.split('\n') if domain.strip()]
            else:
                config["custom_domains"] = []

            # 处理子域名
            if self.use_subdomain_checkbox.isChecked():
                config["subdomain"] = self.subdomain_edit.text()

        return config

    def set_tunnel_config(self, config: dict):
        """设置穿透配置"""
        self.name_edit.setText(config.get("name", ""))

        # 设置类型
        tunnel_type = config.get("type", "tcp")
        index = self.type_combo.findText(tunnel_type)
        if index >= 0:
            self.type_combo.setCurrentIndex(index)

        self.local_ip_edit.setText(config.get("local_ip", "127.0.0.1"))
        self.local_port_edit.setValue(config.get("local_port", 22))

        if tunnel_type in ['tcp', 'udp']:
            self.remote_port_edit.setValue(config.get("remote_port", 2222))
        elif tunnel_type in ['http', 'https']:
            domains = config.get("custom_domains", [])
            if domains:
                self.domains_edit.setText('\n'.join(domains))

            subdomain = config.get("subdomain", "")
            if subdomain:
                self.use_subdomain_checkbox.setChecked(True)
                self.subdomain_edit.setText(subdomain)

        self.use_encryption_checkbox.setChecked(config.get("use_encryption", False))
        self.use_compression_checkbox.setChecked(config.get("use_compression", False))

    def accept(self):
        """确认时验证配置"""
        config = self.get_tunnel_config()

        # 基本验证
        if not config["name"]:
            QMessageBox.warning(self, "错误", "请输入规则名称")
            self.name_edit.setFocus()
            return

        if not config["local_ip"]:
            QMessageBox.warning(self, "错误", "请输入本地IP地址")
            self.local_ip_edit.setFocus()
            return

        # 根据类型进行特定验证
        if config["type"] in ['http', 'https']:
            domains = config.get("custom_domains", [])
            if not domains and not config.get("subdomain"):
                QMessageBox.warning(self, "错误", "HTTP/HTTPS类型需要指定域名或子域名")
                return

        super().accept()


class TunnelEditDialog(TunnelConfigDialog):
    """编辑穿透规则对话框"""

    def __init__(self, tunnel_config: dict, parent=None):
        super().__init__(parent)
        self.setWindowTitle("编辑穿透规则")
        self.set_tunnel_config(tunnel_config)