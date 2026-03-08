"""
FRP穿透规则模板库

提供常用的穿透配置模板
"""

from typing import Dict, List, Optional


class TunnelTemplates:
    """穿透规则模板库"""

    # 预定义模板
    PREDEFINED_TEMPLATES = {
        'ssh': {
            'id': 'ssh',
            'name': 'SSH端口转发',
            'type': 'tcp',
            'local_ip': '127.0.0.1',
            'local_port': 22,
            'remote_port': 2222,
            'custom_domains': [],
            'description': '将本地SSH端口映射到远程服务器，常用于远程管理',
            'icon': '🔐',
            'category': '远程管理'
        },
        'http': {
            'id': 'http',
            'name': 'HTTP网站穿透',
            'type': 'http',
            'local_ip': '127.0.0.1',
            'local_port': 80,
            'remote_port': 8080,
            'custom_domains': [],
            'description': '穿透HTTP网站，需要配置域名指向服务器',
            'icon': '🌐',
            'category': 'Web服务'
        },
        'https': {
            'id': 'https',
            'name': 'HTTPS网站穿透',
            'type': 'https',
            'local_ip': '127.0.0.1',
            'local_port': 443,
            'remote_port': 8443,
            'custom_domains': [],
            'description': '穿透HTTPS网站，需要配置域名和SSL证书',
            'icon': '🔒',
            'category': 'Web服务'
        },
        'rdp': {
            'id': 'rdp',
            'name': 'Windows远程桌面',
            'type': 'tcp',
            'local_ip': '127.0.0.1',
            'local_port': 3389,
            'remote_port': 33389,
            'custom_domains': [],
            'description': '穿透Windows远程桌面(RDP)端口',
            'icon': '🖥️',
            'category': '远程管理'
        },
        'vnc': {
            'id': 'vnc',
            'name': 'VNC远程控制',
            'type': 'tcp',
            'local_ip': '127.0.0.1',
            'local_port': 5900,
            'remote_port': 5900,
            'custom_domains': [],
            'description': '穿透VNC远程控制端口',
            'icon': '📺',
            'category': '远程管理'
        },
        'smb': {
            'id': 'smb',
            'name': 'SMB文件共享',
            'type': 'tcp',
            'local_ip': '127.0.0.1',
            'local_port': 445,
            'remote_port': 8445,
            'custom_domains': [],
            'description': '穿透Windows文件共享(SMB)端口',
            'icon': '📁',
            'category': '文件共享'
        },
        'ftp': {
            'id': 'ftp',
            'name': 'FTP文件传输',
            'type': 'tcp',
            'local_ip': '127.0.0.1',
            'local_port': 21,
            'remote_port': 2121,
            'custom_domains': [],
            'description': '穿透FTP文件传输协议',
            'icon': '📤',
            'category': '文件共享'
        },
        'mysql': {
            'id': 'mysql',
            'name': 'MySQL数据库',
            'type': 'tcp',
            'local_ip': '127.0.0.1',
            'local_port': 3306,
            'remote_port': 3306,
            'custom_domains': [],
            'description': '穿透MySQL数据库端口',
            'icon': '🗄️',
            'category': '数据库'
        },
        'redis': {
            'id': 'redis',
            'name': 'Redis缓存',
            'type': 'tcp',
            'local_ip': '127.0.0.1',
            'local_port': 6379,
            'remote_port': 6379,
            'custom_domains': [],
            'description': '穿透Redis缓存端口',
            'icon': '⚡',
            'category': '数据库'
        },
        'mongodb': {
            'id': 'mongodb',
            'name': 'MongoDB数据库',
            'type': 'tcp',
            'local_ip': '127.0.0.1',
            'local_port': 27017,
            'remote_port': 27017,
            'custom_domains': [],
            'description': '穿透MongoDB数据库端口',
            'icon': '🍃',
            'category': '数据库'
        },
        'postgresql': {
            'id': 'postgresql',
            'name': 'PostgreSQL数据库',
            'type': 'tcp',
            'local_ip': '127.0.0.1',
            'local_port': 5432,
            'remote_port': 5432,
            'custom_domains': [],
            'description': '穿透PostgreSQL数据库端口',
            'icon': '🐘',
            'category': '数据库'
        },
        'dns': {
            'id': 'dns',
            'name': 'DNS服务',
            'type': 'tcp',
            'local_ip': '127.0.0.1',
            'local_port': 53,
            'remote_port': 5353,
            'custom_domains': [],
            'description': '穿透DNS服务端口',
            'icon': '🌍',
            'category': '网络服务'
        }
    }

    def __init__(self):
        """初始化模板库"""
        self.templates = self.PREDEFINED_TEMPLATES.copy()

    @staticmethod
    def get_template(template_id: str) -> Optional[Dict]:
        """
        获取指定模板

        Args:
            template_id: 模板ID

        Returns:
            Dict: 模板配置，如果不存在则返回None
        """
        template = TunnelTemplates.PREDEFINED_TEMPLATES.get(template_id)
        if template:
            # 返回模板的副本，避免修改原模板
            return template.copy()
        return None

    @staticmethod
    def get_all_templates() -> List[Dict]:
        """
        获取所有模板

        Returns:
            List[Dict]: 模板列表
        """
        return list(TunnelTemplates.PREDEFINED_TEMPLATES.values())

    @staticmethod
    def get_templates_by_category(category: str) -> List[Dict]:
        """
        根据分类获取模板

        Args:
            category: 分类名称

        Returns:
            List[Dict]: 该分类下的模板列表
        """
        return [
            template for template in TunnelTemplates.PREDEFINED_TEMPLATES.values()
            if template.get('category') == category
        ]

    @staticmethod
    def get_categories() -> List[str]:
        """
        获取所有分类

        Returns:
            List[str]: 分类列表
        """
        categories = set()
        for template in TunnelTemplates.PREDEFINED_TEMPLATES.values():
            if 'category' in template:
                categories.add(template['category'])
        return sorted(list(categories))

    @staticmethod
    def create_custom_template(config: Dict) -> Dict:
        """
        创建自定义模板

        Args:
            config: 自定义配置

        Returns:
            Dict: 完整的模板配置
        """
        template = {
            'id': config.get('id', 'custom'),
            'name': config.get('name', '自定义穿透'),
            'type': config.get('type', 'tcp'),
            'local_ip': config.get('local_ip', '127.0.0.1'),
            'local_port': config.get('local_port', 22),
            'remote_port': config.get('remote_port', 2222),
            'custom_domains': config.get('custom_domains', []),
            'description': config.get('description', '自定义穿透规则'),
            'icon': config.get('icon', '⚙️'),
            'category': config.get('category', '自定义')
        }
        return template

    @staticmethod
    def validate_template(template: Dict) -> tuple[bool, List[str]]:
        """
        验证模板配置是否有效

        Args:
            template: 模板配置

        Returns:
            tuple[bool, List[str]]: (是否有效, 错误列表)
        """
        errors = []

        # 检查必需字段
        required_fields = ['name', 'type', 'local_ip', 'local_port']
        for field in required_fields:
            if field not in template:
                errors.append(f"缺少必需字段: {field}")

        # 检查类型
        if 'type' in template:
            valid_types = ['tcp', 'udp', 'http', 'https', 'stcp', 'xtcp']
            if template['type'] not in valid_types:
                errors.append(f"无效的穿透类型: {template['type']}")

        # 检查端口范围
        if 'local_port' in template:
            port = template['local_port']
            if not isinstance(port, int) or port < 1 or port > 65535:
                errors.append(f"本地端口无效: {port}")

        if 'remote_port' in template:
            port = template['remote_port']
            if not isinstance(port, int) or port < 1 or port > 65535:
                errors.append(f"远程端口无效: {port}")

        # TCP/UDP类型需要remote_port
        if template.get('type') in ['tcp', 'udp'] and 'remote_port' not in template:
            errors.append("TCP/UDP类型必须指定remote_port")

        # HTTP/HTTPS类型需要custom_domains
        if template.get('type') in ['http', 'https']:
            if not template.get('custom_domains'):
                errors.append("HTTP/HTTPS类型必须指定custom_domains")

        return len(errors) == 0, errors

    def get_template_summary(self) -> Dict:
        """
        获取模板库摘要信息

        Returns:
            Dict: 摘要信息
        """
        categories = self.get_categories()
        category_count = {}

        for category in categories:
            category_count[category] = len(self.get_templates_by_category(category))

        return {
            'total_templates': len(self.PREDEFINED_TEMPLATES),
            'categories': categories,
            'category_count': category_count
        }
